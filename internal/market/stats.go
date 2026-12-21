package market

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/localfile"
)

const statsTTL = 6 * time.Hour
const maxStatsAge = 24 * time.Hour

var simpleStat = regexp.MustCompile(`^(explicit|implicit|fractured|crafted|enchant|desecrated|rune)\.stat_[0-9]{1,10}$`)

type statSnapshot struct {
	Updated time.Time
	Arity   map[string]int
}

func (s statSnapshot) valid(now time.Time) bool {
	// A partial or unrelated response must not wipe a usable snapshot.
	return !s.Updated.After(now) && now.Sub(s.Updated) < maxStatsAge &&
		len(s.Arity) >= 1000 && s.Arity["explicit.stat_3299347043"] == 1 &&
		s.Arity["implicit.stat_3299347043"] == 1
}

func loadStats(path string, now time.Time) statSnapshot {
	f, err := os.Open(path)
	if err != nil {
		return statSnapshot{}
	}
	defer func() { _ = f.Close() }()
	var s statSnapshot
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil || json.Unmarshal(data, &s) != nil || !s.valid(now) {
		return statSnapshot{}
	}
	return s
}

func (c *Client) fetchStats(ctx context.Context) (statSnapshot, error) {
	// A background refresh yields to active listing searches and their pauses.
	select {
	case c.offerSlot <- struct{}{}:
		defer c.endOffer()
	default:
		return statSnapshot{}, ErrQueueBusy
	}
	if !c.SearchLimit().Until.IsZero() {
		return statSnapshot{}, ErrLimited
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, TradeURL+"/data/stats", nil)
	if err != nil {
		return statSnapshot{}, err
	}
	var response struct {
		Result []struct{ Entries []struct{ ID, Text string } }
	}
	if err = c.do(req, rateStats, requestPolicy{throttle: true}, 4<<20, &response); err != nil {
		return statSnapshot{}, err
	}
	s := statSnapshot{Updated: time.Now(), Arity: make(map[string]int)}
	for _, group := range response.Result {
		for _, entry := range group.Entries {
			if !simpleStat.MatchString(entry.ID) || strings.TrimSpace(entry.Text) == "" {
				continue
			}
			n := strings.Count(entry.Text, "#")
			if prev, ok := s.Arity[entry.ID]; ok && prev != n {
				n = -1
			}
			s.Arity[entry.ID] = n
		}
	}
	if !s.valid(s.Updated) {
		return statSnapshot{}, errors.New("incomplete Trade stat list")
	}
	return s, nil
}

// MaintainStats runs once in the background for the official listings source.
// No clipboard data or search payload is needed to refresh availability.
func (c *Client) MaintainStats(ctx context.Context, dir string) {
	path := filepath.Join(dir, "trade-stats.json")
	s := loadStats(path, time.Now())
	item.SetTradeStats(s.Arity)
	delay := max(15*time.Second, time.Until(s.Updated.Add(statsTTL)))
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if !s.Updated.IsZero() && time.Since(s.Updated) >= maxStatsAge {
			item.SetTradeStats(nil)
			s = statSnapshot{}
		}
		next, err := c.fetchStats(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			delay = time.Hour
			if errors.Is(err, ErrLimited) || errors.Is(err, ErrQueueBusy) {
				delay = 5 * time.Minute
			}
			if !s.Updated.IsZero() {
				delay = min(delay, time.Until(s.Updated.Add(maxStatsAge)))
			}
			slog.Warn("Trade stat refresh deferred", "error", err, "retry", delay)
			continue
		}
		s = next
		item.SetTradeStats(s.Arity)
		if err := localfile.WriteJSON(path, s); err != nil {
			slog.Warn("cannot save Trade stats", "error", err)
		}
		slog.Info("Trade stats refreshed", "ids", len(s.Arity))
		delay = statsTTL
	}
}
