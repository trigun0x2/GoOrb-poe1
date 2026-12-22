package trade

import (
	"fmt"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func newSearch(it item.Item, craft bool) Search {
	s := Search{Item: it, Mode: Online, CraftBase: craft}
	s.initScope()
	if craft {
		s.SameBase = true
		if it.Rarity == "Magic" {
			s.Rarity = Magic
		}
	}

	used := s.addProperties()
	s.addModifiers(used)
	s.addCraftFilters()
	s.addBaseFields()
	s.SetBounds(BoundMin)
	return s
}

func (s *Search) addModifiers(used []HideReason) {
	it := s.Item
	var totals statTotals
	var contributions []contribution
	var candidates []int
	for i, m := range it.Mods {
		if it.Name == "Mageblood" && len(m.IDs) == 1 && strings.HasPrefix(m.IDs[0], legacyPrefix) {
			continue
		}
		source := modifierSource(m)
		first := len(s.Rows)
		if len(m.Parts) > 0 {
			s.addParts(m, source)
		} else {
			s.Rows = append(s.Rows, modifierRow(it, m, source))
		}
		for j := first; j < len(s.Rows); j++ {
			r := &s.Rows[j]
			r.HiddenBy = s.modifierVisibility(m, *r, used[i])
			r.Enabled = s.selectModifier(m, *r)
			if r.Local() || !r.Available() || s.exactSearch() {
				continue
			}
			if it.Rarity == "Unique" {
				if r.Variant || used[i] == Visible && !ordinaryAnoint(it, m) && m.Kind != "skill" {
					candidates = append(candidates, j)
				}
			} else if (it.Rarity == "Rare" || it.Rarity == "Magic") && used[i] == Visible {
				if ids := totals.add(m); len(ids) > 0 {
					contributions = append(contributions, contribution{j, ids})
				}
			}
		}
	}
	switch {
	case it.Name == "Mageblood":
		s.addLegacies()
	case it.Rarity == "Unique":
		s.selectUniqueRolls(candidates)
	default:
		s.addTotals(totals, contributions)
	}
}

func modifierSource(m item.Mod) string {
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
	return source
}

func modifierRow(it item.Item, m item.Mod, source string) Row {
	r := Row{Label: m.Text, Source: source, ids: m.IDs, value: m.Value, Better: m.Better, Invert: m.Invert, Decimal: m.Decimal, Variant: it.Variant(m)}
	r.SourceText = m.Raw
	r.Pending = m.CandidateID != "" && !r.Available()
	r.Kind, r.Tier, r.Section = m.Kind, m.Tier, m.Section
	if !r.Variant {
		r.sources = m.TradeSources()
		r.anySource = r.CanSwitchSource()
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
	return r
}

func (s *Search) addProperties() []HideReason {
	it := s.Item
	qualityFactor := 1.0
	if !it.Corrupted && !it.Mirrored && !it.Sanctified && it.Quality < 20 {
		qualityFactor = 120 / (100 + float64(it.Quality))
	}
	gear := !s.exactSearch()
	var spans map[string]statSpan
	var used []HideReason
	if gear {
		spans, used = equipmentSpans(it, qualityFactor)
	} else {
		used = make([]HideReason, len(it.Mods))
	}

	add := func(label, group, key string, v float64, on bool) {
		if v <= 0 {
			return
		}
		row := s.property(label, group, key, v, on)
		if qualityFactor > 1 && (key == "pdps" || key == "dps" && it.PhysicalDPS > 0 || key == "ar" || key == "ev" || key == "es" || key == "ward") {
			row.Label = labelFor(it, key, label) + " (20%)  " + format(v)
		}
		if key == "crit" || key == "block" {
			row.Label += "%"
		}
		row.Decimal = key == "aps" || key == "crit" || key == "reload_time"
		if key == "reload_time" {
			row.Better = -1
		}
		if span, ok := spans[key]; ok {
			row.Range = &[2]float64{min(v, span.low), max(v, span.high)}
			row.perfectOnly = span.fracturedT1
			row.AllowZeroMin = it.Rarity != "Unique"
		}

		s.Rows = append(s.Rows, row)
	}
	add("Gem level", "misc_filters", "gem_level", float64(it.GemLevel), true)
	add("Waystone tier", "map_filters", "map_tier", float64(it.MapTier), true)
	for _, prop := range it.Waystone {
		f, ok := waystoneFields[prop.Name]
		if !ok {
			continue
		}
		label := it.Language.Text(prop.Name, f.ru)
		r := Row{Kind: "waystone", key: f.key, group: "map_filters", value: new(float64(prop.Value)), Better: 1, AllowZeroMin: true}
		r.Label = label + "  " + r.RollText(float64(prop.Value))
		s.Rows = append(s.Rows, r)
	}
	if gear {
		pdps := it.PhysicalDPS * qualityFactor
		damage := pdps + it.ElementalDPS
		equip := func(label, key string, v float64, on bool) { add(label, "equipment_filters", key, v, on) }
		showPhysical, showElemental := pdps >= damage*0.67, it.ElementalDPS >= damage*0.15
		equip("Physical DPS", "pdps", pdps, physicalWeapon(it) && showPhysical)
		if it.ElementalDPS > 0 {
			equip("Total DPS", "dps", damage, true)
		}
		equip("Elemental DPS", "edps", it.ElementalDPS, showElemental)
		for i := range s.Rows {
			r := &s.Rows[i]
			if r.key == "pdps" && !showPhysical || r.key == "edps" && !showElemental {
				r.HiddenBy = MinorContribution
			}
		}
		equip("Armour", "ar", float64(it.Armour)*qualityFactor, true)
		equip("Evasion", "ev", float64(it.Evasion)*qualityFactor, true)
		equip("Energy Shield", "es", float64(it.Shield)*qualityFactor, true)
		equip("Block Chance", "block", float64(it.Block), false)
		equip("Runic Ward", "ward", float64(it.Ward)*qualityFactor, false)
		equip("Attacks per Second", "aps", it.AttacksPerSecond, false)
		equip("Critical Hit Chance", "crit", it.CritChance, false)
		equip("Reload Time", "reload_time", it.ReloadTime, false)
		equip("Spirit", "spirit", float64(it.Spirit), true)
	}
	return used
}

func labelFor(it item.Item, key, label string) string {
	if it.Language == item.Russian && russianLabel[key] != "" {
		return russianLabel[key]
	}
	return label
}
func (s Search) property(label, group, key string, v float64, on bool) Row {
	return Row{Label: labelFor(s.Item, key, label) + "  " + format(v), group: group, key: key, value: &v, Enabled: on, Better: 1}
}

func (s *Search) addBaseFields() {
	it := s.Item
	category := categoryFor(it)
	add := func(label, group, key string, v float64, on bool) {
		if v <= 0 {
			return
		}
		r := s.property(label, group, key, v, on)
		r.HiddenBy = SecondaryProperty
		s.Rows = append(s.Rows, r)
	}
	add("Item level", "type_filters", "ilvl", float64(it.Level), s.exactSearch() && it.Rarity != "Unique" && levelCap(category) > 1 && category != "flask" && category != "flask.charm")
	add("Quality", "type_filters", "quality", float64(it.Quality), qualitySelected(it))
	if it.Rarity == "Gem" {
		add("Sockets", "misc_filters", "gem_sockets", float64(it.Sockets), false)
	} else {
		add("Sockets", "equipment_filters", "rune_sockets", float64(it.Sockets), socketsSelected(it))
	}
}

var russianLabel = map[string]string{
	"aps": "Атак в секунду", "crit": "Шанс критического удара", "reload_time": "Время перезарядки", "spirit": "Дух", "block": "Шанс блока", "ward": "Рунический оберег",
	"gem_level": "Уровень камня", "map_tier": "Уровень путевого камня",
	"dps": "Общий DPS", "pdps": "Физический DPS", "edps": "Стихийный DPS",
	"ar": "Броня", "ev": "Уклонение", "es": "Энергетический щит",
	"ilvl": "Уровень предмета", "quality": "Качество", "gem_sockets": "Гнёзда", "rune_sockets": "Гнёзда",
}
