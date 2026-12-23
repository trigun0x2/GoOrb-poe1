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
	rateStats
	scout
	rateEndpoints
)

type RateWindow struct {
	Rule        string
	Used, Limit uint32
	Period      time.Duration
}

type RateSnapshot struct {
	Observed, RetryUntil, ServerUntil time.Time
	Windows                           []RateWindow
}

// Safety distinguishes our spare request from a full window or server penalty.
type SearchLimit struct {
	Until                   time.Time
	Safety, Server, Startup bool
}

func (c *Client) SearchLimit() SearchLimit {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updateRetry(time.Now())
	return c.requestLimit(RateSearch)
}

// Called under c.mu. A new search also needs room for its first fetch.
// Loading existing IDs does not spend a search slot.
func (c *Client) requestLimit(endpoint RateEndpoint) SearchLimit {
	until := c.limits[endpoint].guardUntil
	if endpoint == RateSearch && c.limits[RateFetch].guardUntil.After(until) {
		until = c.limits[RateFetch].guardUntil
	}
	if c.retry.After(until) {
		until = c.retry
	}
	gate := SearchLimit{Until: until, Safety: c.retry.IsZero() && !until.IsZero()}
	gate.Server = !c.limits[endpoint].Penalty.IsZero()
	if endpoint == RateSearch && !c.limits[RateFetch].Penalty.IsZero() {
		gate.Server = true
	}
	startup := c.limits[endpoint].StartupUntil
	if endpoint == RateSearch && c.limits[RateFetch].StartupUntil.After(startup) {
		startup = c.limits[RateFetch].StartupUntil
	}
	if !c.guardDisabled && startup.After(until) {
		gate.Until = startup
		gate.Startup = c.retry.IsZero()
		gate.Safety = false
	}
	return gate
}

// A single expiring slot can be only milliseconds away when the warning
// starts. Anchor the minimum rest to actual traffic, never to UI polling.
func (c *Client) protectSearch(now time.Time) {
	for _, b := range c.limits[RateSearch].Budgets {
		if b.Limit > 1 && b.Used >= b.Limit-1 {
			if until := now.Add(30 * time.Second); until.After(c.searchPause) {
				c.searchPause = until
			}
			return
		}
	}
}

// Requests already counted by the server can share a timestamp. Never
// allocate an entry per request based on an untrusted header count.
type rateBatch struct {
	At    time.Time
	Count uint32
}

type rateBudget struct {
	RateWindow
	Batches []rateBatch
}

type rateState struct {
	Observed, Penalty, StartupUntil time.Time
	retryUntil, guardUntil          time.Time
	Budgets                         []rateBudget
}

// Preserve the age of individual requests when the server reorders its rules.
func (s *rateState) syncWindows(rules []RateWindow, now time.Time, extra time.Duration, allowDecrease bool) {
	type key struct {
		rule   string
		limit  uint32
		period time.Duration
	}
	old := make(map[key]rateBudget, len(s.Budgets))
	for _, b := range s.Budgets {
		old[key{b.Rule, b.Limit, b.Period}] = b
	}
	s.Budgets = make([]rateBudget, len(rules))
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
		if w.Used > b.Used {
			b.add(now, w.Used-b.Used)
		} else if allowDecrease && w.Used < b.Used {
			// The server can expire part of a batch restored from disk.
			// Keep the newest reservations and their original expiry times.
			b.releaseOldest(b.Used - w.Used)
		}
		s.Budgets[i] = b
	}
}

func (b *rateBudget) releaseOldest(count uint32) {
	for count > 0 {
		n := min(count, b.Batches[0].Count)
		b.Batches[0].Count -= n
		b.Used -= n
		count -= n
		if b.Batches[0].Count == 0 {
			b.Batches = b.Batches[1:]
		}
	}
}

func (b *rateBudget) expire(now time.Time, extra time.Duration) {
	for len(b.Batches) > 0 && now.Sub(b.Batches[0].At) >= b.Period+extra {
		b.releaseOldest(b.Batches[0].Count)
	}
}

func (b *rateBudget) add(now time.Time, count uint32) {
	b.Batches = append(b.Batches, rateBatch{now, count})
	b.Used += count
}

// Find when another request fits with one slot left. With a one-call rule,
// the normal full-window check already makes us wait for the only slot.
func (b *rateBudget) reserveUntil(extra time.Duration) time.Time {
	if b.Limit > 1 && b.Used >= b.Limit-1 {
		remaining := b.Used
		for _, batch := range b.Batches {
			remaining -= batch.Count
			if remaining < b.Limit-1 {
				return batch.At.Add(b.Period + extra)
			}
		}
	}
	return time.Time{}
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

// SetRateLimitGuard controls local pauses. Keep tracking usage and honoring
// server cooldowns even while the user has turned off the guard.
func (c *Client) SetRateLimitGuard(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.guardDisabled = !enabled
	c.updateRetry(time.Now())
}

// Keep server penalties separate from the adjustable local windows.
// The extra time affects slot expiry only, never the normal request pace.
func (c *Client) updateRetry(now time.Time) {
	c.retry = time.Time{}
	for endpoint := range rateEndpoints {
		state := &c.limits[endpoint]
		if !now.Before(state.Penalty) {
			state.Penalty = time.Time{}
		}
		if !now.Before(state.StartupUntil) {
			state.StartupUntil = time.Time{}
		}
		state.retryUntil = state.Penalty
		state.guardUntil = time.Time{}
		if !c.guardDisabled && endpoint == RateSearch && now.Before(c.searchPause) {
			state.guardUntil = c.searchPause
		}
		extra := c.extra(endpoint)
		for i := range state.Budgets {
			b := &state.Budgets[i]
			b.expire(now, extra)
			if c.guardDisabled && endpoint != scout {
				continue
			}
			if until := b.reserveUntil(extra); endpoint != scout && until.After(state.guardUntil) {
				state.guardUntil = until
			}
			if b.Used >= b.Limit {
				until := b.Batches[0].At.Add(b.Period + extra)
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
	if endpoint == scout {
		return
	}
	if len(state.Budgets) == 0 {
		state.StartupUntil = now.Add(5 * time.Second)
		return
	}
	for i := range state.Budgets {
		b := &state.Budgets[i]
		b.expire(now, c.extra(endpoint))
		// With the guard off, retain the newest full window for history.
		if b.Used == b.Limit {
			b.releaseOldest(1)
		}
		b.add(now, 1)
	}
	if endpoint == RateSearch {
		c.protectSearch(now)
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
	s := RateSnapshot{Observed: state.Observed, RetryUntil: state.retryUntil, ServerUntil: state.Penalty, Windows: make([]RateWindow, len(state.Budgets))}
	extra := c.extra(endpoint)
	for i, b := range state.Budgets {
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

func logRule(rule string) string {
	switch rule {
	case "IP", "ACCOUNT", "CLIENT":
		return rule
	}
	return "OTHER"
}

// Only numeric counters and known rule names go into the diagnostic log.
// Keep server values separate from the local rolling estimate.
type rateLogWindow struct {
	Rule    string `json:"rule"`
	Period  uint32 `json:"period_s"`
	Limit   uint32 `json:"limit"`
	Used    uint32 `json:"server_used"`
	Local   uint32 `json:"local_used"`
	Penalty uint32 `json:"penalty_s"`
	Blocked uint32 `json:"blocked_s"`
}

// With the guard enabled a full window blocks even after a successful call.
// The third number in the definition is a potential penalty. Only the
// state reports how many seconds of a penalty are currently in effect.
func (c *Client) recordLimits(endpoint RateEndpoint, resp *http.Response, now time.Time) {
	h := resp.Header
	var rules []RateWindow
	var logged []rateLogWindow
	var delay, blockedFor time.Duration
	retryAfter := retryDelay(h.Get("Retry-After"))
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable && h.Get("Retry-After") != "" {
		delay = retryAfter
		if delay == 0 {
			delay = time.Minute
		}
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
			blockedFor = max(blockedFor, time.Duration(blocked)*time.Second)
			if i >= len(limits) {
				continue
			}
			allowed, window, penalty, ok := triple(limits[i])
			if !ok || window == 0 || period != window || allowed == 0 {
				continue
			}
			duration := time.Duration(window) * time.Second
			rule := strings.ToUpper(name)
			rules = append(rules, RateWindow{rule, min(used, allowed), allowed, duration})
			if len(logged) < 16 {
				rule = logRule(rule)
				logged = append(logged, rateLogWindow{rule, window, allowed, used, 0, penalty, blocked})
			}
		}
	}
	delay = max(delay, blockedFor)
	c.mu.Lock()
	defer c.mu.Unlock()
	state := &c.limits[endpoint]
	if delay > 0 && now.Add(delay).After(state.Penalty) {
		state.Penalty = now.Add(delay)
	}
	applied := !now.Before(state.Observed) && (len(rules) > 0 || len(state.Budgets) == 0)
	if applied {
		// Trade calls are serialized by offerSlot, exchange by its worker.
		// Scout can have concurrent requests whose reservations are still pending.
		allowDecrease := endpoint != scout && resp.StatusCode == http.StatusOK && blockedFor == 0
		state.syncWindows(rules, now, c.extra(endpoint), allowDecrease)
		state.Observed = now
		if endpoint == RateSearch {
			c.protectSearch(now)
		}
	}
	if endpoint != scout && !now.Before(state.Observed) {
		if len(rules) > 0 {
			state.StartupUntil = time.Time{}
		} else if next := now.Add(5 * time.Second); next.After(state.StartupUntil) {
			state.StartupUntil = next
		}
	}
	c.updateRetry(now)
	if endpoint == scout {
		return
	}
	if applied {
		for i := range logged {
			logged[i].Local = state.Budgets[i].Used
		}
	}
	gate := c.requestLimit(endpoint)
	name := [...]string{"search", "fetch", "exchange", "stats"}[endpoint]
	log := slog.With("endpoint", name, "status", resp.StatusCode, "windows", logged,
		"window_count", len(rules), "applied", applied, "guard_enabled", !c.guardDisabled, "extra_ms", c.limitExtra.Milliseconds(),
		"retry_after_s", math.Ceil(retryAfter.Seconds()), "blocked_s", blockedFor.Seconds(),
		"pause_seconds", max(0, math.Ceil(gate.Until.Sub(now).Seconds())), "safety", gate.Safety)
	if endpoint == RateSearch || endpoint == RateFetch {
		// Counts separate header parsing from actual reuse without logging secrets.
		headers := len(h.Values("Set-Cookie"))
		sent := 0
		if resp.Request != nil {
			sent = len(resp.Request.Cookies())
		}
		log = log.With("set_cookie_received", headers > 0, "cookie_sent", sent > 0,
			"set_cookie_headers", headers, "set_cookie_parsed", len(resp.Cookies()), "cookies_sent", sent)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		kind := "other"
		switch strings.ToLower(strings.TrimSpace(strings.SplitN(h.Get("Content-Type"), ";", 2)[0])) {
		case "application/json":
			kind = "json"
		case "text/html":
			kind = "html"
		case "":
			kind = "absent"
		}
		// 429 can arrive without any rule headers. Keep the prior estimate
		// separate from counters actually returned by the server.
		var local []RateWindow
		if len(rules) == 0 {
			for _, b := range state.Budgets[:min(16, len(state.Budgets))] {
				w := b.RateWindow
				w.Rule = logRule(w.Rule)
				local = append(local, w)
			}
		}
		log.Warn("trade rate limited", "rate_headers", h.Get("X-Rate-Limit-Rules") != "", "policy_present", h.Get("X-Rate-Limit-Policy") != "", "response_type", kind, "retry_header", h.Get("Retry-After") != "", "local_estimate", local)
	} else {
		log.Info("trade limits")
	}
}
