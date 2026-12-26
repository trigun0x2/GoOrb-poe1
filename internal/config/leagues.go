package config

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const LimitStep = 500 * time.Millisecond

const maxCustomLeagues = 16

var ErrCustomLeagues = errors.New("invalid league names")

type DisabledCaches struct {
	Search   bool `json:"search,omitempty"`
	Fetch    bool `json:"fetch,omitempty"`
	Ninja    bool `json:"ninja,omitempty"`
	Exchange bool `json:"exchange,omitempty"`
}

type Leagues struct {
	Current               []string          `json:"current"`
	Custom                []string          `json:"custom,omitempty"` // private leagues
	Updated               time.Time         `json:"updated"`
	Selected              string            `json:"selected,omitempty"`
	Mode                  trade.ListingMode `json:"listingMode,omitempty"`
	ShowRateLimit         bool              `json:"showRateLimit,omitempty"`
	DisableRateLimitGuard bool              `json:"disableRateLimitGuard,omitempty"`
	DisabledCaches        DisabledCaches    `json:"disabledCaches,omitzero"`
	RateLimitExtraMS      int64             `json:"rateLimitExtraMs,omitempty"`
}

func (p Leagues) LimitExtra() time.Duration {
	ms := p.RateLimitExtraMS
	if ms < market.MinLimitExtra.Milliseconds() || ms > market.MaxLimitExtra.Milliseconds() || ms%LimitStep.Milliseconds() != 0 {
		return market.DefaultLimitExtra
	}
	return time.Duration(ms) * time.Millisecond
}

func LoadLeagues(path string, extra []string) Leagues {
	fallback := Leagues{Current: []string{"Covens", "Hardcore Covens"}, Mode: trade.Online}
	data, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	var p Leagues
	if json.Unmarshal(data, &p) != nil || len(p.Current) == 0 || len(p.Current) > 16 {
		return fallback
	}
	for _, name := range p.Current {
		if trade.ValidateLeague(name) != nil {
			return fallback
		}
	}
	if p.Custom, err = CustomLeagues(p.Custom); err != nil {
		p.Custom = nil
	}
	p.Normalize(extra)
	return p
}

// CustomLeagues trims the names and drops blanks and duplicates. Case matters,
// because the trade site expects the exact name.
func CustomLeagues(lines []string) ([]string, error) {
	var names []string
	for _, line := range lines {
		name := strings.TrimSpace(line)
		if name == "" || slices.Contains(names, name) {
			continue
		}
		if trade.ValidateLeague(name) != nil || len(names) == maxCustomLeagues {
			return nil, ErrCustomLeagues
		}
		names = append(names, name)
	}
	return names, nil
}

func (p Leagues) IsPublic(name string) bool {
	return name == "Standard" || name == "Hardcore" || slices.Contains(p.Current, name)
}

// IsPrivate reports a league the user added by name.
func (p Leagues) IsPrivate(name string) bool {
	return !p.IsPublic(name) && slices.Contains(p.Custom, name)
}

func (p *Leagues) Normalize(extra []string) {
	p.Mode = p.Mode.Normalize()
	if !p.IsPublic(p.Selected) && !slices.Contains(extra, p.Selected) && !slices.Contains(p.Custom, p.Selected) {
		p.Selected = ""
	}
}

func (p Leagues) Options(extra []string) []string {
	names := slices.Clone(p.Current)
	for _, list := range [][]string{p.Custom, {"Standard", "Hardcore"}, extra} {
		for _, name := range list {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

func (p Leagues) Name() string {
	if p.Selected != "" {
		return p.Selected
	}
	if len(p.Current) > 0 {
		return p.Current[0]
	}
	return "Standard"
}
