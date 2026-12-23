package config

import (
	"encoding/json"
	"os"
	"slices"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const LimitStep = 500 * time.Millisecond

type DisabledCaches struct {
	Search   bool `json:"search,omitempty"`
	Fetch    bool `json:"fetch,omitempty"`
	Scout    bool `json:"scout,omitempty"`
	Exchange bool `json:"exchange,omitempty"`
}

type Leagues struct {
	Current               []string          `json:"current"`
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
	fallback := Leagues{Current: []string{"Conquerors of Wraeclast", "HC Conquerors of Wraeclast"}, Mode: trade.Online}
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
	p.Normalize(extra)
	return p
}

func (p Leagues) IsPublic(name string) bool {
	return name == "Standard" || name == "Hardcore" || slices.Contains(p.Current, name)
}

func (p *Leagues) Normalize(extra []string) {
	p.Mode = p.Mode.Normalize()
	if !p.IsPublic(p.Selected) && !slices.Contains(extra, p.Selected) {
		p.Selected = ""
	}
}

func (p Leagues) Options(extra []string) []string {
	names := slices.Clone(p.Current)
	for _, list := range [][]string{{"Standard", "Hardcore"}, extra} {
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
