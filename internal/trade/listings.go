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
	Seller, Currency                                           string
	Amount                                                     float64
	Indexed                                                    time.Time
	Instant, Online                                            bool
	name, base, rarity                                         string
	corrupted, twiceCorrupted, fractured, mirrored, sanctified bool
	values                                                     map[string]*float64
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
	ID      string
	Gone    bool
	Item    offerItem
	Listing OfferDetails
}
type offerItem struct {
	Name, BaseType, TypeLine, League, Rarity                                                      string
	FrameType                                                                                     *int
	Corrupted, Fractured                                                                          bool
	DoubleCorrupted, Duplicated, Mirrored, Sanctified                                             bool
	Ilvl                                                                                          int
	MapTier                                                                                       int
	Sockets                                                                                       []json.RawMessage
	ExplicitMods, ImplicitMods, RuneMods, FracturedMods, DesecratedMods, EnchantMods, CraftedMods []modLine
	Extended                                                                                      struct{ Dps, Pdps, Edps, Ar, Ev, Es float64 }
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
// already been filtered by the provider.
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
		x.setItem(it)
		if !labelOK(x.base) || x.rarity == "" {
			continue
		}
		seen[row.ID] = true
		out = append(out, x)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("No priced listings for %s in this response", league)
	}
	return out, nil
}

// Online results are already filtered. Missing or unsupported modifier data
// must not discard a valid price, but a different league must still be rejected.
func (l OfferDetails) OnlineOffer(raw json.RawMessage, league string) (Listing, bool) {
	x, ok := l.Offer()
	if !ok || len(raw) == 0 {
		return x, ok
	}
	var it offerItem
	if json.Unmarshal(raw, &it) != nil {
		var meta struct{ League string }
		return x, json.Unmarshal(raw, &meta) == nil && (meta.League == "" || meta.League == league)
	}
	if it.League != "" && it.League != league {
		return Listing{}, false
	}
	x.setItem(it)
	return x, true
}

func (x *Listing) setItem(it offerItem) {
	if it.BaseType == "" {
		it.BaseType = it.TypeLine
	}
	if it.Rarity == "" && it.FrameType != nil && *it.FrameType >= 0 && *it.FrameType <= 5 {
		it.Rarity = []string{"Normal", "Magic", "Rare", "Unique", "Gem", "Currency"}[*it.FrameType]
	}
	x.name, x.base, x.rarity = it.Name, it.BaseType, it.Rarity
	x.corrupted, x.twiceCorrupted = it.Corrupted || it.DoubleCorrupted, it.DoubleCorrupted
	x.fractured, x.mirrored, x.sanctified = it.Fractured || len(it.FracturedMods) > 0, it.Mirrored || it.Duplicated, it.Sanctified
	x.values = map[string]*float64{}
	e := it.Extended
	if it.MapTier == 0 && strings.HasPrefix(it.BaseType, "Waystone (Tier ") {
		fmt.Sscanf(it.BaseType, "Waystone (Tier %d)", &it.MapTier)
	}
	if it.MapTier > 0 {
		x.values["map_tier"] = new(float64(it.MapTier))
	}
	for k, v := range map[string]float64{"ilvl": float64(it.Ilvl), "rune_sockets": float64(len(it.Sockets)), "ar": e.Ar, "ev": e.Ev, "es": e.Es, "dps": e.Dps, "pdps": e.Pdps, "edps": e.Edps} {
		if v > 0 {
			x.values[k] = new(v)
		}
	}
	var totals statTotals
	legacies, distinct := 0, 0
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
			totals.add(m)
			for _, id := range m.IDs {
				if line.Hash != "" && id != line.Hash && !strings.HasPrefix(id, line.Hash+"|") {
					continue
				}
				v := m.Value
				if strings.HasPrefix(id, legacyPrefix) {
					legacies++
					if x.values[id] == nil {
						distinct++
					}
					v = new(1.0)
				}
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
	for id, v := range map[string]float64{
		totalLife: totals.life.value + 2*totals.strength.value, totalMana: totals.mana.value + 2*totals.intelligence.value,
		totalStrength: totals.strength.value, totalDexterity: totals.dexterity.value, totalIntelligence: totals.intelligence.value, totalAllAttrs: totals.allAttrs.value,
		totalElemental: totals.elemental.value, totalChaos: totals.chaos.value, totalSpeed: totals.speed.value,
	} {
		if v != 0 {
			x.values[id] = new(v)
		}
	}
	if legacies == 4 {
		x.values[duplicatesKey] = new(float64(4 - distinct))
	}
}

func (x Listing) PhysicalDPS() (float64, bool) {
	v := x.values["pdps"]
	if v == nil {
		return 0, false
	}
	return *v, true
}

func (x Listing) Roll(r Row) (float64, bool) {
	if !r.Numeric() {
		return 0, false
	}
	ids := r.ids
	if r.key != "" {
		ids = []string{r.key}
	}
	for _, id := range ids {
		if v := x.values[id]; v != nil {
			if r.Invert {
				return -*v, true
			}
			return *v, true
		}
	}
	return 0, false
}

// Match applies the current UI bounds to an imported batch, preserving the site's order.
func (s Search) Match(rows []Listing) []Listing {
	var hits []Listing
	mode := s.Mode.Normalize()
	category := s.Category()
	it := s.Item
	rarity := s.rarity()
	for _, x := range rows {
		available := x.Online && mode != Instant || x.Instant && mode != Online
		if x.base != it.Base && (s.SameBase || category == "" || categoryFor(item.Item{Base: x.base}) != category) {
			continue
		}
		sameRarity := strings.EqualFold(x.rarity, rarity)
		if rarity == "nonunique" {
			sameRarity = strings.EqualFold(x.rarity, "Normal") || strings.EqualFold(x.rarity, "Magic") || strings.EqualFold(x.rarity, "Rare")
		}
		if !sameRarity || it.Rarity == "Unique" && it.Name != x.name || !available ||
			s.Corruption == Corrupted && !x.corrupted || s.Corruption == Uncorrupted && x.corrupted ||
			s.Corruption == NotTwiceCorrupted && x.twiceCorrupted ||
			s.excludeMirrored() && x.mirrored || s.excludeSanctified() && x.sanctified ||
			exactPreset(it) && !it.Fractured && x.fractured {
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
