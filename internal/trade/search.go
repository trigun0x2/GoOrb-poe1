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

// Rarity is a trade filter, independent of the copied item's rarity.
type Rarity string

const (
	AnyRarity Rarity = ""
	NonUnique Rarity = "nonunique"
	Normal    Rarity = "normal"
	Magic     Rarity = "magic"
	Rare      Rarity = "rare"
	Unique    Rarity = "unique"
)

// BoundMode follows the order of the four property buttons.
type BoundMode int

const (
	BoundMin BoundMode = iota
	BoundSuggested
	BoundMax
	BoundExact
)

type Search struct {
	Item       item.Item
	Rows       []Row
	Bounds     BoundMode
	Mode       ListingMode
	SameBase   bool
	Rarity     Rarity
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
	Pending                   bool
	Tier                      int
	Enabled                   bool
	Min, Max                  string
	value                     *float64
	group, key                string
	ids                       []string
	sources                   []string
	anySource                 bool
	part                      string
	Range                     *[2]float64
	AllowZeroMin              bool
	Better                    int
	Invert, Decimal, Variant  bool
	// Some trade IDs encode a fixed number even though the item has no roll.
	Fixed                             bool
	autoMin, autoMax                  string
	perfectOnly, noTolerance, covered bool
}

func (r Row) Default(upper bool) string {
	if upper {
		return r.autoMax
	}
	return r.autoMin
}

func (r Row) Available() bool { return r.group != "" || len(r.ids) > 0 }
func (r Row) Numeric() bool   { return r.Available() && r.value != nil }
func (r Row) Local() bool     { return r.part != "" }

func (r Row) CanSwitchSource() bool { return len(r.sources) > 1 }

// The clipboard kind and column preference stay tied to the original item.
func (r Row) FilterSource() string {
	if r.anySource {
		return "any"
	}
	return r.Kind
}

func (r *Row) ToggleSource() {
	if !r.CanSwitchSource() {
		return
	}
	r.anySource = !r.anySource
	r.Enabled = true
}

func (r Row) filterIDs() []string {
	if r.anySource {
		return r.sources
	}
	return r.ids
}

// ColumnKey deliberately excludes the translated label, roll and search bounds.
func (r Row) ColumnKey() string {
	if !r.Numeric() {
		return ""
	}
	if r.Local() {
		return r.ids[0] + ":" + r.part
	}
	if r.key != "" {
		return r.key
	}
	return strings.Join(r.ids, ",")
}

func (r Row) RollText(v float64) string {
	s := format(v)
	switch r.ColumnKey() {
	case "quality", totalElemental, totalChaos, totalSpeed, "map_iir", "map_packsize", "map_rare_monsters", "map_magic_monsters", "map_bonus":
		return s + "%"
	}
	// Equipment rows can mention estimated DPS at (20%) quality.
	if r.key == "" && strings.Contains(r.Label, "%") {
		return s + "%"
	}
	return s
}

func (r Row) Secondary() bool {
	if !r.Available() {
		return false
	}
	if r.covered {
		return true
	}
	switch r.key {
	case "quality", "ilvl", "rune_sockets", "gem_sockets", "dps", "pdps", "edps":
		return true
	}
	return false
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
	spans := equipmentSpans(it, qualityFactor)
	add := func(label, group, key string, v float64, on bool) {
		if v > 0 {
			if it.Language == item.Russian && russianLabel[key] != "" {
				label = russianLabel[key]
			}
			if qualityFactor > 1 && (key == "pdps" || key == "dps" && it.PhysicalDPS > 0 || key == "ar" || key == "ev" || key == "es") {
				label += " (20%)"
			}
			row := Row{Label: label + "  " + format(v), group: group, key: key, value: &v, Enabled: on, Better: 1}
			if span, ok := spans[key]; ok {
				row.Range = &[2]float64{min(v, span.low), max(v, span.high)}
				row.perfectOnly = span.fracturedT1
				row.AllowZeroMin = it.Rarity != "Unique"
			}
			s.Rows = append(s.Rows, row)
		}
	}
	add("Gem level", "misc_filters", "gem_level", float64(it.GemLevel), true)
	add("Waystone tier", "map_filters", "map_tier", float64(it.MapTier), true)
	for _, prop := range it.Waystone {
		f := waystoneFields[prop.Name]
		label := it.Language.Text(prop.Name, f.ru)
		r := Row{Kind: "waystone", key: f.key, Better: 1, AllowZeroMin: true}
		if f.key != "" {
			r.group, r.value = "map_filters", new(float64(prop.Value))
		}
		r.Label = label + "  " + r.RollText(float64(prop.Value))
		s.Rows = append(s.Rows, r)
	}
	gear := !exactPreset(it)
	pdps := it.PhysicalDPS * qualityFactor
	damage := pdps + it.ElementalDPS
	physical := gear && physicalWeapon(it) && pdps >= damage*0.67
	add("Physical DPS", "equipment_filters", "pdps", pdps, physical)
	add("Total DPS", "equipment_filters", "dps", damage, gear && it.ElementalDPS > 0)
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
		if len(m.Parts) > 0 {
			s.addParts(m, source)
			continue
		}
		r := Row{Label: m.Text, Source: source, ids: m.IDs, value: m.Value, Better: m.Better, Invert: m.Invert, Decimal: m.Decimal, Variant: it.Variant(m)}
		r.SourceText = m.Raw
		r.Pending = m.CandidateID != "" && !r.Available()
		r.Kind, r.Tier = m.Kind, m.Tier
		if !r.Variant {
			r.sources = m.TradeSources()
		}
		r.Fixed = m.Value != nil && len(m.Rolls) == 0 && m.Raw != ""
		// A tier describes this item's roll, not the lowest searchable tier.
		// Keep Range intact for presets and for unique items with a fixed pool.
		r.AllowZeroMin = it.Rarity != "Unique" && r.Numeric() && !r.Fixed && r.Original() > 0
		if r.Variant {
			r.Source = "Variant"
		}
		r.noTolerance = m.CharmSlot
		if r.Numeric() && len(m.Rolls) > 0 {
			span := spanOf(m)
			r.perfectOnly = span.fracturedT1
			if span.low != span.high {
				r.Range = &[2]float64{span.low, span.high}
			} else {
				r.noTolerance = true
			}
		}
		if m.Kind == "implicit" {
			// Keep implicits opt-in, including their contribution to the
			// initial pseudo thresholds. Listing totals still count all sources.
			r.covered = it.Rarity == "Unique" && r.Range == nil && categoryFor(it) != "jewel"
		} else if it.Rarity == "Unique" {
			r.covered = !r.Variant && r.Range == nil && m.Kind == "explicit"
		} else if gear && (it.Rarity == "Rare" || it.Rarity == "Magic") {
			r.covered = totals.add(m)
		} else if r.Available() && it.MapTier == 0 {
			switch categoryFor(it) {
			case "map.tablet", "sanctum.relic", "flask.charm":
				r.Enabled = true
			default:
				r.Enabled = m.Kind == "fractured" ||
					m.Kind == "explicit" && m.Tier > 0 && m.Tier <= 2 && !it.Fractured
			}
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
	add("Item level", "type_filters", "ilvl", float64(it.Level), it.Rarity == "Normal")
	add("Quality", "type_filters", "quality", float64(it.Quality), qualitySelected(it))
	if it.Rarity == "Gem" {
		add("Sockets", "misc_filters", "gem_sockets", float64(it.Sockets), false)
	} else {
		add("Sockets", "equipment_filters", "rune_sockets", float64(it.Sockets), socketsSelected(it))
	}
	s.SetBounds(BoundMin)
	return s
}

var russianLabel = map[string]string{
	"gem_level": "Уровень камня", "map_tier": "Уровень путевого камня",
	"dps": "Общий DPS", "pdps": "Физический DPS", "edps": "Стихийный DPS",
	"ar": "Броня", "ev": "Уклонение", "es": "Энергетический щит",
	"ilvl": "Уровень предмета", "quality": "Качество", "gem_sockets": "Гнёзда", "rune_sockets": "Гнёзда",
}

// RoundBound rounds outwards. Keep hundredths for small fractional stats
// so that moving a handle cannot narrow the requested interval.
func RoundBound(value, delta float64, decimal, upper bool) float64 {
	scale := 1.0
	if decimal && math.Abs(value) < 10 {
		scale = 100
	}
	target := value - delta
	if upper {
		target = value + delta
	}
	units := target * scale
	nearest := math.Round(units)
	if math.Abs(units-nearest) < 1e-9 {
		return nearest/scale + 0
	}
	if upper {
		return math.Ceil(units)/scale + 0
	}
	return math.Floor(units)/scale + 0
}

// Keep the raw range intact for perfect-roll detection and preset resets.
func (r Row) Limits() (low, high float64, ok bool) {
	if r.Range == nil {
		return 0, 0, false
	}
	return RoundBound(r.Range[0], 0, r.Decimal, false), RoundBound(r.Range[1], 0, r.Decimal, true), true
}

// Tolerance is the base percentage for the automatic preset. Individual
// filters can narrow it further when the item supplies roll bounds.
func (s Search) Tolerance() int {
	if s.Item.Rarity == "Magic" && (s.Item.Corrupted || s.Item.Mirrored || s.Item.Sanctified) {
		return 0
	}
	switch categoryFor(s.Item) {
	case "map.tablet", "sanctum.relic":
		if exactPreset(s.Item) {
			return 0
		}
	case "map":
		return 10
	}
	if exactPreset(s.Item) {
		return 2
	}
	return 10
}

func (s *Search) SetBounds(mode BoundMode) {
	s.Bounds = mode
	percent := float64(s.Tolerance())
	magicPerfect := s.Item.Rarity == "Magic" && (s.Category() == "jewel" || s.Category() == "map.tablet")
	for i := range s.Rows {
		r := &s.Rows[i]
		if !r.Numeric() {
			continue
		}
		v := r.Original()
		r.autoMin, r.autoMax = format(v), format(v)
		if mode != BoundExact && r.Fixed && len(r.ids) == 1 && strings.HasPrefix(r.ids[0], legacyPrefix) {
			r.Min, r.Max = "", ""
			continue
		}
		switch {
		case mode == BoundExact || r.Fixed:
			r.Min, r.Max = r.autoMin, r.autoMax
			continue
		case mode == BoundMin:
			r.Min, r.Max = r.autoMin, ""
			continue
		case mode == BoundMax:
			r.Min, r.Max = "", r.autoMax
			continue
		case r.Better == 0 || r.key == "map_tier" || r.key == "gem_level":
			r.Min, r.Max = r.autoMin, r.autoMax
			continue
		}
		if r.key == "" || r.group == "map_filters" || r.group == "equipment_filters" && r.key != "rune_sockets" {
			// Compare with the raw roll before precision rounding. Unique
			// tolerance uses the spread of possible rolls, not the value.
			v = *r.value
			b := r.Range
			spread := math.Abs(v)
			perfect := b == nil || r.Better > 0 && v >= b[1] || r.Better < 0 && v <= b[0]
			if s.Item.Rarity == "Unique" {
				spread = 0
				if !perfect {
					spread = b[1] - b[0]
				}
			}
			if r.noTolerance || (magicPerfect || r.perfectOnly) && perfect {
				spread = 0
			}
			delta := spread * percent / 100
			lo, hi := RoundBound(v, delta, r.Decimal, false), RoundBound(v, delta, r.Decimal, true)
			if low, high, ok := r.Limits(); ok {
				lo, hi = max(lo, low), min(hi, high)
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

// Numeric bounds are in Trade's sign convention, including inverted stats.
func (r Row) numericBounds(lang item.Language) (float64, float64, error) {
	b := [2]float64{math.Inf(-1), math.Inf(1)}
	for k, str := range [...]string{r.Min, r.Max} {
		if str == "" {
			continue
		}
		v, err := strconv.ParseFloat(str, 64)
		if err != nil || math.IsNaN(v) || math.Abs(v) > 1e9 {
			return 0, 0, errors.New(lang.Text("Invalid number", "Некорректное число"))
		}
		b[k] = v
	}
	if b[0] > b[1] {
		return 0, 0, errors.New(lang.Text("Min exceeds max", "Минимум больше максимума"))
	}
	if r.Invert {
		return -b[1], -b[0], nil
	}
	return b[0], b[1], nil
}

func (r Row) bounds(lang item.Language) (object, error) {
	lo, hi, err := r.numericBounds(lang)
	if err != nil {
		return nil, err
	}
	b := object{}
	if !math.IsInf(lo, -1) {
		b["min"] = lo
	}
	if !math.IsInf(hi, 1) {
		b["max"] = hi
	}
	return b, nil
}

func ValidateLeague(league string) error {
	if league == "" || strings.TrimSpace(league) != league || len(league) > 100 ||
		strings.ContainsAny(league, "/\\?#") || strings.IndexFunc(league, unicode.IsControl) >= 0 ||
		league == "." || league == ".." {
		return errors.New("invalid league")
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

func (s Search) excludeFractured() bool {
	it := s.Item
	if !exactPreset(it) || it.Fractured || it.Rarity == "Currency" || it.Rarity == "Gem" {
		return false
	}
	for _, r := range s.Rows {
		if r.Enabled && !r.Local() {
			for _, id := range r.filterIDs() {
				if strings.HasPrefix(id, "fractured.") {
					return false
				}
			}
		}
	}
	return true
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
	if name := s.UniqueName(); name != "" {
		q["name"] = name
	}
	if s.CanFilterRarity() && s.Rarity != AnyRarity {
		set("type_filters", "rarity", object{"option": s.Rarity})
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
	if s.excludeFractured() {
		set("misc_filters", "fractured_item", object{"option": "false"})
	}
	and := []object{}
	stats := []object{}
	var presence map[string]bool
	for _, r := range s.Rows {
		if !r.Enabled || !r.Available() {
			continue
		}
		b, err := r.bounds(it.Language)
		if err != nil {
			return nil, fmt.Errorf("%w — %s", err, r.Label)
		}
		// Trade has one pair of bounds per ID. Validate each local range
		// above, then ask for the shared stat once without numeric bounds.
		if r.Local() {
			id := r.ids[0]
			if presence == nil {
				presence = make(map[string]bool)
			}
			if !presence[id] {
				and = append(and, object{"id": id, "value": object{}})
				presence[id] = true
			}
			continue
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
		for _, id := range r.filterIDs() {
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
