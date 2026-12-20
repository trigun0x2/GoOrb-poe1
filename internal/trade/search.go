// Package trade builds search filters and links, and matches imported offers.
package trade

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/item"
)

// ListingMode is the trade site's query.status.option.
type ListingMode string

const (
	Online    ListingMode = "online"
	Instant   ListingMode = "securable"
	Available ListingMode = "available"
)

func (m ListingMode) Normalize() ListingMode {
	if m == Instant || m == Available {
		return m
	}
	return Online
}

type Corruption uint8

const (
	AnyCorruption Corruption = iota
	Corrupted
	Uncorrupted
	NotTwiceCorrupted
)

type Search struct {
	Item       item.Item
	Rows       []Row
	Exact      bool
	Mode       ListingMode
	SameBase   bool
	Corruption Corruption
}

// The shortcut and the editable range share one filter.
func (s Search) LevelRow() *Row {
	for i := range s.Rows {
		if s.Rows[i].key == "ilvl" {
			return &s.Rows[i]
		}
	}
	return nil
}

type Row struct {
	Label, Source, SourceText string
	Kind                      string
	Tier                      int
	Enabled                   bool
	Min, Max                  string
	value                     *float64
	group, key                string
	ids                       []string
	Range                     *[2]float64
	AllowZeroMin              bool
	Better                    int
	Invert, Decimal, Variant  bool
	// Some trade IDs encode a fixed number even though the item has no roll.
	Fixed            bool
	autoMin, autoMax string
	perfectOnly      bool
}

func (r Row) Default(upper bool) string {
	if upper {
		return r.autoMax
	}
	return r.autoMin
}

func (r Row) Available() bool { return r.group != "" || len(r.ids) > 0 }
func (r Row) Numeric() bool   { return r.Available() && r.value != nil }
func (r Row) Secondary() bool {
	switch r.key {
	case "quality", "ilvl", "rune_sockets", "gem_sockets", "dps", "pdps", "edps":
		return true
	}
	return !r.Available()
}

// Original returns the item's roll independently of the edited search bounds.
func (r Row) Original() float64 {
	if r.value == nil {
		return 0
	}
	return math.Round(*r.value*100) / 100
}
func format(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

func New(it item.Item) Search {
	s := Search{Item: it, Mode: Online}
	s.initScope()
	qualityFactor := 1.0
	if !it.Corrupted && !it.Mirrored && !it.Sanctified && it.Quality < 20 {
		qualityFactor = 120 / (100 + float64(it.Quality))
	}
	add := func(label, group, key string, v float64, on bool) {
		if v > 0 {
			if it.Language == item.Russian && russianLabel[key] != "" {
				label = russianLabel[key]
			}
			if qualityFactor > 1 && (key == "pdps" || key == "dps" && it.PhysicalDPS > 0 || key == "ar" || key == "ev" || key == "es") {
				label += " (20%)"
			}
			s.Rows = append(s.Rows, Row{Label: label + "  " + format(v), group: group, key: key, value: &v, Enabled: on, Better: 1})
		}
	}
	add("Gem level", "misc_filters", "gem_level", float64(it.GemLevel), true)
	add("Waystone tier", "map_filters", "map_tier", float64(it.MapTier), true)
	gear := !exactPreset(it)
	pdps := it.PhysicalDPS * qualityFactor
	damage := pdps + it.ElementalDPS
	physical := gear && physicalWeapon(it) && pdps >= damage*0.67
	add("Physical DPS", "equipment_filters", "pdps", pdps, physical)
	add("Total DPS", "equipment_filters", "dps", it.DPS+pdps-it.PhysicalDPS, gear && it.ElementalDPS > 0)
	add("Elemental DPS", "equipment_filters", "edps", it.ElementalDPS, gear && it.ElementalDPS >= damage*0.15)
	add("Armour", "equipment_filters", "ar", float64(it.Armour)*qualityFactor, gear)
	add("Evasion", "equipment_filters", "ev", float64(it.Evasion)*qualityFactor, gear)
	add("Energy Shield", "equipment_filters", "es", float64(it.Shield)*qualityFactor, gear)
	var totals statTotals
	for _, m := range it.Mods {
		if it.Name == "Mageblood" && len(m.IDs) == 1 && strings.HasPrefix(m.IDs[0], legacyPrefix) {
			continue
		}
		source := m.Kind
		if m.Affix != "" {
			source += " / " + m.Affix
		}
		if m.Tier > 0 {
			source += fmt.Sprintf(" T%d", m.Tier)
		}
		if m.Rank > 0 {
			source += fmt.Sprintf(" R%d", m.Rank)
		}
		r := Row{Label: m.Text, Source: source, ids: m.IDs, value: m.Value, Better: m.Better, Invert: m.Invert, Decimal: m.Decimal, Variant: it.Variant(m)}
		r.SourceText = m.Raw
		r.Kind, r.Tier = m.Kind, m.Tier
		r.Fixed = m.Value != nil && len(m.Rolls) == 0 && m.Raw != ""
		// A tier describes this item's roll, not the lowest searchable tier.
		// Keep Range intact for presets and for unique items with a fixed pool.
		r.AllowZeroMin = it.Rarity != "Unique" && r.Numeric() && !r.Fixed && r.Original() > 0
		if r.Variant {
			r.Source = "Variant"
		}
		r.perfectOnly = m.Kind == "fractured" && m.Tier == 1 || m.CharmSlot
		if r.Numeric() && len(m.Rolls) > 0 && len(m.Rolls) <= 2 {
			lo, hi := 0.0, 0.0
			known := true
			for _, roll := range m.Rolls {
				if roll.Range == nil {
					known = false
					break
				}
				a, b := roll.Range[0], roll.Range[1]
				lo += min(a, b, roll.Value)
				hi += max(a, b, roll.Value)
			}
			if known {
				n := float64(len(m.Rolls))
				r.Range = &[2]float64{lo / n, hi / n}
			}
		}
		if gear && (it.Rarity == "Rare" || it.Rarity == "Magic") {
			totals.add(m)
		} else if r.Available() && it.Rarity != "Unique" && it.MapTier == 0 {
			r.Enabled = m.Kind == "implicit" && !it.Fractured || m.Kind == "fractured" ||
				m.Kind == "explicit" && m.Tier > 0 && m.Tier <= 2 && !it.Fractured || it.Category() == "TowerAugment"
		}
		s.Rows = append(s.Rows, r)
	}
	if it.Name == "Mageblood" {
		s.addLegacies()
	} else if it.Rarity == "Unique" {
		s.selectUniqueRolls()
	} else {
		s.addTotals(totals)
	}
	add("Item level", "type_filters", "ilvl", float64(it.Level), false)
	add("Quality", "type_filters", "quality", float64(it.Quality), qualitySelected(it))
	if it.Rarity == "Gem" {
		add("Sockets", "misc_filters", "gem_sockets", float64(it.Sockets), false)
	} else {
		add("Sockets", "equipment_filters", "rune_sockets", float64(it.Sockets), it.Corrupted)
	}
	s.SetExact(false)
	return s
}

var russianLabel = map[string]string{
	"gem_level": "Уровень камня", "map_tier": "Уровень путевого камня",
	"dps": "Общий DPS", "pdps": "Физический DPS", "edps": "Стихийный DPS",
	"ar": "Броня", "ev": "Уклонение", "es": "Энергетический щит",
	"ilvl": "Уровень предмета", "quality": "Качество", "gem_sockets": "Гнёзда", "rune_sockets": "Гнёзда",
}

func (s *Search) SetExact(exact bool) {
	s.Exact = exact
	for i := range s.Rows {
		r := &s.Rows[i]
		if !r.Numeric() {
			continue
		}
		v := r.Original()
		r.autoMin, r.autoMax = format(v), format(v)
		if !exact && r.Fixed && len(r.ids) == 1 && strings.HasPrefix(r.ids[0], legacyPrefix) {
			r.Min, r.Max = "", ""
			continue
		}
		if exact || r.Fixed || r.Better == 0 || r.key == "map_tier" || r.key == "gem_level" {
			r.Min, r.Max = r.autoMin, r.autoMax
			continue
		}
		delta := math.Abs(v) / 10
		b := r.Range
		perfect := b == nil || r.Better > 0 && v >= b[1] || r.Better < 0 && v <= b[0]
		if s.Item.Rarity == "Unique" && len(r.ids) > 0 {
			// A unique's tolerance is based on the possible spread, not the roll.
			delta = 0
			if !perfect {
				delta = (b[1] - b[0]) / 10
				if s.Item.Name == "Mageblood" {
					delta = (b[1] - b[0]) * 0.02
				}
			}
		}
		if r.key == "rune_sockets" || r.key == "gem_sockets" || r.key == "ilvl" || r.key == "quality" || r.key == duplicatesKey || r.perfectOnly && perfect {
			delta = 0
		}
		if delta > 0 {
			scale := 1.0
			if r.Decimal && math.Abs(v) < 10 {
				scale = 10
				if math.Abs(v) < 2.3 {
					scale = 100
				}
			}
			lo, hi := math.Floor((v-delta)*scale+1e-9)/scale, math.Ceil((v+delta)*scale-1e-9)/scale
			if b := r.Range; b != nil {
				lo, hi = max(lo, b[0]), min(hi, b[1])
			}
			r.autoMin, r.autoMax = format(lo), format(hi)
		}
		r.Min, r.Max = "", ""
		if r.Better > 0 {
			r.Min = r.autoMin
		} else {
			r.Max = r.autoMax
		}
	}
}

type object = map[string]any

func (r Row) bounds(lang item.Language) (object, error) {
	b := object{}
	for k, str := range map[string]string{"min": r.Min, "max": r.Max} {
		if str == "" {
			continue
		}
		v, err := strconv.ParseFloat(str, 64)
		if err != nil || math.IsNaN(v) || math.Abs(v) > 1e9 {
			return nil, errors.New(lang.Text("Invalid number", "Некорректное число"))
		}
		b[k] = v
	}
	if b["min"] != nil && b["max"] != nil && b["min"].(float64) > b["max"].(float64) {
		return nil, errors.New(lang.Text("Min exceeds max", "Минимум больше максимума"))
	}
	if r.Invert {
		inverted := object{}
		if v, ok := b["min"].(float64); ok {
			inverted["max"] = -v
		}
		if v, ok := b["max"].(float64); ok {
			inverted["min"] = -v
		}
		return inverted, nil
	}
	return b, nil
}

func ValidateLeague(league string) error {
	if league == "" || strings.TrimSpace(league) != league || len(league) > 100 ||
		strings.ContainsAny(league, "/\\?#") || strings.IndexFunc(league, unicode.IsControl) >= 0 ||
		league == "." || league == ".." {
		return errors.New("Invalid league")
	}
	return nil
}

func (s Search) URL(league string) (string, error) {
	if err := ValidateLeague(league); err != nil {
		return "", errors.New(s.Item.Language.Text(err.Error(), "Некорректная лига"))
	}
	data, err := s.Payload()
	if err != nil {
		return "", err
	}
	query := strings.ReplaceAll(url.QueryEscape(string(data)), "+", "%20")
	link := "https://www.pathofexile.com/trade2/search/poe2/" + url.PathEscape(league) + "?q=" + query
	if len(link) > 8000 {
		return "", errors.New(s.Item.Language.Text("URL too long — select fewer filters", "Слишком длинная ссылка. Убери часть фильтров"))
	}
	return link, nil
}

// Payload contains only the effective filters, in ascending price order.
func (s Search) Payload() ([]byte, error) {
	it := s.Item
	if !s.HasTradeName() {
		return nil, errors.New(it.Language.Text("No English name in the catalogue", "Нет английского названия в справочнике"))
	}
	groups := map[string]object{}
	set := func(group, key string, value any) {
		if groups[group] == nil {
			groups[group] = object{"filters": object{}}
		}
		groups[group]["filters"].(object)[key] = value
	}
	q := object{"status": object{"option": s.Mode.Normalize()}, "filters": groups}
	if category := s.Category(); category != "" && !s.SameBase {
		set("type_filters", "category", object{"option": category})
	} else {
		q["type"] = it.Base
	}
	if it.Rarity == "Unique" && it.Name != "" {
		q["name"] = it.Name
	}
	if it.Rarity != "Currency" && it.Rarity != "Gem" {
		set("type_filters", "rarity", object{"option": s.rarity()})
	}
	if s.Corruption == NotTwiceCorrupted {
		set("misc_filters", "twice_corrupted", object{"option": "false"})
	} else if s.Corruption != AnyCorruption {
		set("misc_filters", "corrupted", object{"option": strconv.FormatBool(s.Corruption == Corrupted)})
	}
	if s.excludeMirrored() {
		set("misc_filters", "mirrored", object{"option": "false"})
	}
	if s.excludeSanctified() {
		set("misc_filters", "sanctified", object{"option": "false"})
	}
	if exactPreset(it) && !it.Fractured && it.Rarity != "Currency" && it.Rarity != "Gem" {
		set("misc_filters", "fractured_item", object{"option": "false"})
	}
	and := []object{}
	stats := []object{}
	for _, r := range s.Rows {
		if !r.Enabled || !r.Available() {
			continue
		}
		b, err := r.bounds(it.Language)
		if err != nil {
			return nil, fmt.Errorf("%w — %s", err, r.Label)
		}
		if r.key == duplicatesKey {
			group, err := s.duplicateFilter(b)
			if err != nil {
				return nil, err
			}
			if group != nil {
				stats = append(stats, group)
			}
			continue
		}
		if r.group != "" {
			if len(b) > 0 {
				set(r.group, r.key, b)
			}
			continue
		}
		var options []object
		for _, id := range r.ids {
			options = append(options, object{"id": id, "value": b})
		}
		if len(options) == 1 {
			and = append(and, options[0])
		} else {
			stats = append(stats, object{"type": "count", "value": object{"min": 1}, "filters": options})
		}
	}
	q["stats"] = append([]object{{"type": "and", "filters": and}}, stats...)
	return json.Marshal(object{"query": q, "sort": object{"price": "asc"}})
}
