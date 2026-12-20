package market

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type RateEndpoint uint8

const (
	MinLimitExtra     = 500 * time.Millisecond
	DefaultLimitExtra = 2 * time.Second
	MaxLimitExtra     = 10 * time.Second
)

const (
	RateSearch RateEndpoint = iota
	RateFetch
	RateExchange
	scout
	rateEndpoints
)

type RateWindow struct {
	Rule        string
	Used, Limit uint32
	Period      time.Duration
}

type RateSnapshot struct {
	Observed, RetryUntil time.Time
	Windows              []RateWindow
}

// SearchLimit describes the shared listing client. Last reserves the final
// search for a deliberate click. A cooldown always takes priority.
type SearchLimit struct {
	Until time.Time
	Last  bool
}

func (c *Client) SearchLimit() SearchLimit {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updateRetry(time.Now())
	return c.searchLimit()
}

// The most restrictive window wins, including overlapping IP/account rules.
// Call under c.mu after expiring old reservations.
func (c *Client) searchLimit() SearchLimit {
	if !c.retry.IsZero() {
		return SearchLimit{Until: c.retry}
	}
	var limit SearchLimit
	for _, b := range c.limits[RateSearch].budgets {
		if b.Used > 0 && b.Limit-b.Used == 1 {
			until := b.batches[0].at.Add(b.Period + c.limitExtra)
			if until.After(limit.Until) {
				limit = SearchLimit{Until: until, Last: true}
			}
		}
	}
	return limit
}

// Requests already counted by the server can share a timestamp. Never
// allocate an entry per request based on an untrusted header count.
type rateBatch struct {
	at    time.Time
	count uint32
}

type rateBudget struct {
	RateWindow
	batches []rateBatch
}

type rateState struct {
	observed, penalty, retryUntil time.Time
	budgets                       []rateBudget
}

// Preserve the age of individual requests when the server reorders its rules.
func (s *rateState) syncWindows(rules []RateWindow, now time.Time, extra time.Duration) {
	type key struct {
		rule   string
		limit  uint32
		period time.Duration
	}
	old := make(map[key]rateBudget, len(s.budgets))
	for _, b := range s.budgets {
		old[key{b.Rule, b.Limit, b.Period}] = b
	}
	s.budgets = make([]rateBudget, len(rules))
	for i, w := range rules {
		k := key{w.Rule, w.Limit, w.Period}
		b, ok := old[k]
		if ok {
			delete(old, k)
			b.expire(now, extra)
		} else {
			b.RateWindow = w
			b.Used = 0
		}
		// A lower server count must not free a local slot early.
		if w.Used > b.Used {
			b.add(now, w.Used-b.Used)
		}
		s.budgets[i] = b
	}
}

func (b *rateBudget) expire(now time.Time, extra time.Duration) {
	for len(b.batches) > 0 && now.Sub(b.batches[0].at) >= b.Period+extra {
		b.Used -= b.batches[0].count
		b.batches = b.batches[1:]
	}
}

func (b *rateBudget) add(now time.Time, count uint32) {
	b.batches = append(b.batches, rateBatch{now, count})
	b.Used += count
}

func (c *Client) extra(endpoint RateEndpoint) time.Duration {
	if endpoint == scout {
		return 0
	}
	return c.limitExtra
}

func (c *Client) SetLimitExtra(extra time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limitExtra = min(MaxLimitExtra, max(MinLimitExtra, extra))
	c.updateRetry(time.Now())
}

// Keep server penalties separate from the adjustable local windows.
// The extra time affects slot expiry only, never the normal request pace.
func (c *Client) updateRetry(now time.Time) {
	c.retry = time.Time{}
	for endpoint := range rateEndpoints {
		state := &c.limits[endpoint]
		if !now.Before(state.penalty) {
			state.penalty = time.Time{}
		}
		state.retryUntil = state.penalty
		extra := c.extra(endpoint)
		for i := range state.budgets {
			b := &state.budgets[i]
			b.expire(now, extra)
			if b.Used >= b.Limit {
				until := b.batches[0].at.Add(b.Period + extra)
				if until.After(state.retryUntil) {
					state.retryUntil = until
				}
			}
		}
		if state.retryUntil.After(c.retry) {
			c.retry = state.retryUntil
		}
	}
}

// Called with the client lock held, after the retry check and before HTTP.
func (c *Client) reserveLimits(endpoint RateEndpoint, now time.Time) {
	state := &c.limits[endpoint]
	if endpoint == scout || len(state.budgets) == 0 {
		return
	}
	for i := range state.budgets {
		state.budgets[i].expire(now, c.extra(endpoint))
		state.budgets[i].add(now, 1)
	}
	c.updateRetry(now)
}

// Snapshots are shared by the main window and all pins. Never poll the
// service for counters or expose the request URL or headers to the UI.
func (c *Client) Limits(endpoint RateEndpoint) RateSnapshot {
	if c == nil || endpoint >= rateEndpoints {
		return RateSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updateRetry(time.Now())
	state := &c.limits[endpoint]
	s := RateSnapshot{Observed: state.observed, RetryUntil: state.retryUntil, Windows: make([]RateWindow, len(state.budgets))}
	extra := c.extra(endpoint)
	for i, b := range state.budgets {
		s.Windows[i] = b.RateWindow
		s.Windows[i].Period += extra
	}
	return s
}

func triple(raw string) (a, b, c uint32, ok bool) {
	parts := strings.SplitN(strings.TrimSpace(raw), ":", 3)
	if len(parts) != 3 {
		return
	}
	for i, dst := range []*uint32{&a, &b, &c} {
		v, err := strconv.ParseUint(parts[i], 10, 32)
		if err != nil {
			return
		}
		*dst = uint32(v)
	}
	return a, b, c, true
}

// A full window blocks the next call even if this response succeeded.
// The third number in the definition is a potential penalty. Only the
// state reports how many seconds of a penalty are currently in effect.
func (c *Client) recordLimits(endpoint RateEndpoint, resp *http.Response, now time.Time) {
	h := resp.Header
	var rules []RateWindow
	var delay time.Duration
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable && h.Get("Retry-After") != "" {
		delay = retryDelay(h.Get("Retry-After"))
	}
	for _, rawName := range strings.Split(h.Get("X-Rate-Limit-Rules"), ",") {
		name := strings.TrimSpace(rawName)
		if name == "" || len(name) > 32 {
			continue
		}
		key := "X-Rate-Limit-" + name
		limits := strings.Split(h.Get(key), ",")
		for i, raw := range strings.Split(h.Get(key+"-State"), ",") {
			used, period, blocked, ok := triple(raw)
			if !ok {
				continue
			}
			delay = max(delay, time.Duration(blocked)*time.Second)
			if i >= len(limits) {
				continue
			}
			allowed, window, _, ok := triple(limits[i])
			if !ok || window == 0 || period != window || allowed == 0 {
				continue
			}
			duration := time.Duration(window) * time.Second
			rules = append(rules, RateWindow{strings.ToUpper(name), min(used, allowed), allowed, duration})
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state := &c.limits[endpoint]
	if delay > 0 && now.Add(delay).After(state.penalty) {
		state.penalty = now.Add(delay)
	}
	if !now.Before(state.observed) && (len(rules) > 0 || len(state.budgets) == 0) {
		state.syncWindows(rules, now, c.extra(endpoint))
		state.observed = now
	}
	c.updateRetry(now)
	if resp.StatusCode == http.StatusTooManyRequests && (endpoint == RateSearch || endpoint == RateFetch) {
		name := "search"
		if endpoint == RateFetch {
			name = "fetch"
		}
		slog.Warn("trade rate limited", "endpoint", name, "status", resp.StatusCode, "pause_seconds", math.Ceil(c.retry.Sub(now).Seconds()))
	}
}
