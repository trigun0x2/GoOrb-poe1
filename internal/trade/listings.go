package trade

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/item"
)

// Listing is a local snapshot. Keep only the fields needed for display and matching.
type Listing struct {
	Seller, Currency     string
	Amount               float64
	Indexed              time.Time
	Instant, Online      bool
	name, base, rarity   string
	corrupted, fractured bool
	values               map[string]*float64
}

type modLine struct{ Description, Hash string }

func (m *modLine) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &m.Description)
	}
	type plain modLine
	return json.Unmarshal(b, (*plain)(m))
}

type savedResult struct {
	ID   string
	Gone bool
	Item struct {
		Name, BaseType, TypeLine, League, Rarity                                                      string
		FrameType                                                                                     *int
		Corrupted, Fractured                                                                          bool
		Ilvl                                                                                          int
		Sockets                                                                                       []json.RawMessage
		ExplicitMods, ImplicitMods, RuneMods, FracturedMods, DesecratedMods, EnchantMods, CraftedMods []modLine
		Extended                                                                                      struct{ Dps, Pdps, Edps, Ar, Ev, Es float64 }
	}
	Listing OfferDetails
}

type OfferDetails struct {
	Indexed time.Time
	Fee     *float64
	Account struct {
		Name   string
		Online json.RawMessage
	}
	Price struct {
		Amount   float64
		Currency string
	}
}

// Offer returns just the fields used in the overlay. Online searches have
// already been filtered by the provider and don't need local modifier parsing.
func (l OfferDetails) Offer() (Listing, bool) {
	if l.Price.Amount <= 0 || !labelOK(l.Price.Currency) || !labelOK(l.Account.Name) {
		return Listing{}, false
	}
	return Listing{
		Seller: l.Account.Name, Amount: l.Price.Amount, Currency: l.Price.Currency,
		Indexed: l.Indexed, Instant: l.Fee != nil,
		Online: len(l.Account.Online) > 0 && (l.Account.Online[0] == '{' || string(l.Account.Online) == "true"),
	}, true
}

func labelOK(s string) bool {
	return len(s) > 0 && len(s) <= 128 && strings.IndexFunc(s, unicode.IsControl) < 0
}

func ParseListings(data string, league string) ([]Listing, error) {
	if len(data) > 2<<20 {
		return nil, errors.New("Trade JSON exceeds 2 MiB")
	}
	var payload struct{ Result []json.RawMessage }
	if json.Unmarshal([]byte(data), &payload) != nil || payload.Result == nil || len(payload.Result) > 100 {
		return nil, errors.New("Paste a trade JSON response with up to 100 results")
	}
	seen := map[string]bool{}
	var out []Listing
	for _, raw := range payload.Result {
		var row savedResult
		if json.Unmarshal(raw, &row) != nil || row.Gone || row.ID == "" || seen[row.ID] {
			continue
		}
		it := row.Item
		x, ok := row.Listing.Offer()
		if !ok || it.League != "" && it.League != league {
			continue
		}
		if it.BaseType == "" {
			it.BaseType = it.TypeLine
		}
		if it.Rarity == "" && it.FrameType != nil && *it.FrameType >= 0 && *it.FrameType <= 5 {
			it.Rarity = []string{"Normal", "Magic", "Rare", "Unique", "Gem", "Currency"}[*it.FrameType]
		}
		if !labelOK(it.BaseType) || it.Rarity == "" {
			continue
		}
		x.name, x.base, x.rarity = it.Name, it.BaseType, it.Rarity
		x.corrupted, x.fractured = it.Corrupted, it.Fractured || len(it.FracturedMods) > 0
		x.values = map[string]*float64{}
		e := it.Extended
		for k, v := range map[string]float64{"ilvl": float64(it.Ilvl), "rune_sockets": float64(len(it.Sockets)), "ar": e.Ar, "ev": e.Ev, "es": e.Es, "dps": e.Dps, "pdps": e.Pdps, "edps": e.Edps} {
			if v > 0 {
				x.values[k] = new(v)
			}
		}
		for kind, lines := range map[string][]modLine{
			"explicit": it.ExplicitMods, "implicit": it.ImplicitMods, "rune": it.RuneMods,
			"fractured": it.FracturedMods, "desecrated": it.DesecratedMods,
			"enchant": it.EnchantMods, "crafted": it.CraftedMods,
		} {
			if len(lines) > 128 {
				continue
			}
			for _, line := range lines {
				if len(line.Description) > 1024 {
					continue
				}
				m := item.ParseMod(strings.TrimSpace(line.Description), item.Mod{Kind: kind})
				for _, id := range m.IDs {
					if line.Hash != "" && id != line.Hash {
						continue
					}
					v := m.Value
					if v != nil && m.Invert {
						v = new(-*v)
					}
					if old, ok := x.values[id]; ok && old != nil && v != nil {
						v = new(*old + *v)
					}
					x.values[id] = v
				}
			}
		}
		seen[row.ID] = true
		out = append(out, x)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("No priced listings for %s in this response", league)
	}
	return out, nil
}

// Match applies the current UI bounds to an imported batch, preserving the site's order.
func (s Search) Match(rows []Listing) []Listing {
	var hits []Listing
	for _, x := range rows {
		it := s.Item
		if x.base != it.Base || !strings.EqualFold(x.rarity, it.Rarity) || it.Rarity == "Unique" && it.Name != x.name ||
			it.Corrupted && !x.corrupted || it.Fractured && !x.fractured ||
			s.Instant && !x.Instant || !s.Instant && !x.Online {
			continue
		}
		hits = append(hits, x)
	}
	for _, r := range s.Rows {
		if !r.Enabled || !r.Available() || len(hits) == 0 {
			continue
		}
		b, err := r.bounds(s.Item.Language)
		if err != nil {
			return nil
		}
		ids := r.ids
		if r.key != "" {
			if len(b) == 0 {
				continue
			}
			ids = []string{r.key}
		}
		keep := hits[:0]
		for _, x := range hits {
			for _, id := range ids {
				v, ok := x.values[id]
				if !ok || v == nil && len(b) > 0 {
					continue
				}
				if lo, ok := b["min"].(float64); ok && *v < lo {
					continue
				}
				if hi, ok := b["max"].(float64); ok && *v > hi {
					continue
				}
				keep = append(keep, x)
				break
			}
		}
		hits = keep
	}
	return hits
}
