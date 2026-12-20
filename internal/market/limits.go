package market

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type RateEndpoint uint8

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

// Snapshots are shared by the main window and all pins. Never poll the
// service for counters or expose the request URL or headers to the UI.
func (c *Client) Limits(endpoint RateEndpoint) RateSnapshot {
	if c == nil || endpoint >= rateEndpoints {
		return RateSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.limits[endpoint]
	s.Windows = slices.Clone(s.Windows)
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
	s := RateSnapshot{Observed: now}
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
			s.Windows = append(s.Windows, RateWindow{strings.ToUpper(name), used, allowed, duration})
			if used >= allowed {
				delay = max(delay, duration)
			}
		}
	}
	if delay > 0 {
		s.RetryUntil = now.Add(delay)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.RetryUntil.After(c.retry) {
		c.retry = s.RetryUntil
	}
	prev := c.limits[endpoint]
	if !now.Before(prev.Observed) {
		if prev.RetryUntil.After(s.RetryUntil) {
			s.RetryUntil = prev.RetryUntil
		}
		c.limits[endpoint] = s
	}
}
