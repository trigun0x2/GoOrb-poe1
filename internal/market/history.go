package market

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/localfile"
)

const maxHistorySize = 2 << 20

// Only rate counters and deadlines belong on disk. URLs, search payloads,
// response bodies and seller information stay out of this file.
type limitHistory struct {
	Version                         int
	Saved, SearchPause, NextRequest time.Time
	States                          [scout]rateState
}

// EnableLimitHistory runs once at startup, before any requests. Do not mix
// quotas from a custom provider with those from the default listing source.
func (c *Client) EnableLimitHistory(dir, source string) {
	sum := sha256.Sum256([]byte(strings.TrimRight(source, "/")))
	c.historyPath = filepath.Join(dir, fmt.Sprintf("limits-%x.json", sum[:12]))
	f, err := os.Open(c.historyPath)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		slog.Warn("cannot read limit history")
		return
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxHistorySize+1))
	var saved limitHistory
	now := time.Now()
	if err != nil || len(data) > maxHistorySize || json.Unmarshal(data, &saved) != nil || !saved.valid(now) {
		slog.Warn("invalid limit history")
		return
	}
	copy(c.limits[:], saved.States[:])
	c.searchPause = saved.SearchPause
	c.nextRequest = saved.NextRequest
	c.updateRetry(now)
}

func (h *limitHistory) valid(now time.Time) bool {
	if h.Version != 1 || h.Saved.IsZero() || h.Saved.After(now.Add(time.Second)) ||
		h.SearchPause.After(h.Saved.Add(30*time.Second)) || h.NextRequest.After(h.Saved.Add(time.Second)) {
		return false
	}
	for _, s := range h.States {
		if s.Observed.After(h.Saved) || s.Penalty.After(h.Saved.Add(7*24*time.Hour)) || s.StartupUntil.After(h.Saved.Add(5*time.Second)) || len(s.Budgets) > 64 {
			return false
		}
		for _, b := range s.Budgets {
			if b.Limit == 0 || b.Used > b.Limit || b.Period < time.Second || b.Period > 7*24*time.Hour || len(b.Rule) == 0 || len(b.Rule) > 32 {
				return false
			}
			var last time.Time
			remaining := b.Used
			for _, batch := range b.Batches {
				if batch.Count == 0 || batch.Count > remaining || batch.At.IsZero() || batch.At.Before(last) || batch.At.After(h.Saved) {
					return false
				}
				remaining -= batch.Count
				last = batch.At
			}
			if remaining != 0 {
				return false
			}
		}
	}
	return true
}

// Listing workers run under offerSlot. Exchange uses a separate client and
// one in-flight request. Do file I/O outside the lock used by the overlay.
func (c *Client) saveLimitHistory() {
	if c.historyPath == "" {
		return
	}
	c.mu.Lock()
	h := limitHistory{Version: 1, Saved: time.Now(), SearchPause: c.searchPause, NextRequest: c.nextRequest}
	copy(h.States[:], c.limits[:scout])
	data, err := json.Marshal(h)
	c.mu.Unlock()
	if err != nil || len(data) > maxHistorySize || localfile.Replace(c.historyPath, data) != nil {
		slog.Warn("cannot save limit history")
	}
}
