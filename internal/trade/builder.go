package trade

import (
	"fmt"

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
		source := modifierSource(m)
		j := len(s.Rows)
		r := modifierRow(it, m, source)
		if r.Kind == "fractured" && s.exactSearch() {
			// An ordinary roll would be lost when the base is crafted.
			r.anySource = false
		}
		r.HiddenBy = s.modifierVisibility(m, r, used[i])
		r.Enabled = s.selectModifier(m, r)
		s.Rows = append(s.Rows, r)
		if !r.Available() || s.exactSearch() {
			continue
		}
		if it.Rarity == "Unique" {
			if r.Variant || used[i] == Visible && !ordinaryAnoint(it, m) {
				candidates = append(candidates, j)
			}
		} else if (it.Rarity == "Rare" || it.Rarity == "Magic") && used[i] == Visible {
			if ids := totals.add(m); len(ids) > 0 {
				contributions = append(contributions, contribution{j, ids})
			}
		}
	}
	if it.Rarity == "Unique" {
		s.selectUniqueRolls(candidates)
	} else {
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
	if !it.Corrupted && !it.Mirrored && it.Quality < 20 {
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
		row.Decimal = key == "aps" || key == "crit"
		if span, ok := spans[key]; ok {
			row.Range = &[2]float64{min(v, span.low), max(v, span.high)}
			row.perfectOnly = span.fracturedT1
			row.AllowZeroMin = it.Rarity != "Unique"
		}

		s.Rows = append(s.Rows, row)
	}
	add("Gem level", "misc_filters", "gem_level", float64(it.GemLevel), true)
	add("Map tier", "map_filters", "map_tier", float64(it.MapTier), true)
	for _, prop := range it.Map {
		f, ok := mapFields[prop.Name]
		if !ok {
			continue
		}
		label := it.Language.Text(prop.Name, f.ru)
		r := Row{Kind: "map", value: new(float64(prop.Value)), Better: 1, AllowZeroMin: true}
		if f.key != "" {
			r.key, r.group = f.key, "map_filters"
		} else {
			r.ids = []string{f.id}
		}
		r.Label = label + "  " + r.RollText(float64(prop.Value))
		s.Rows = append(s.Rows, r)
	}
	if gear {
		pdps := it.PhysicalDPS * qualityFactor
		damage := pdps + it.ElementalDPS
		weapon := func(label, key string, v float64, on bool) { add(label, "weapon_filters", key, v, on) }
		armour := func(label, key string, v float64, on bool) { add(label, "armour_filters", key, v, on) }
		showPhysical, showElemental := pdps >= damage*0.67, it.ElementalDPS >= damage*0.15
		weapon("Physical DPS", "pdps", pdps, physicalWeapon(it) && showPhysical)
		if it.ElementalDPS > 0 {
			weapon("Total DPS", "dps", damage, true)
		}
		weapon("Elemental DPS", "edps", it.ElementalDPS, showElemental)
		for i := range s.Rows {
			r := &s.Rows[i]
			if r.key == "pdps" && !showPhysical || r.key == "edps" && !showElemental {
				r.HiddenBy = MinorContribution
			}
		}
		armour("Armour", "ar", float64(it.Armour)*qualityFactor, true)
		armour("Evasion", "ev", float64(it.Evasion)*qualityFactor, true)
		armour("Energy Shield", "es", float64(it.Shield)*qualityFactor, true)
		armour("Ward", "ward", float64(it.Ward)*qualityFactor, true)
		armour("Chance to Block", "block", float64(it.Block), false)
		weapon("Attacks per Second", "aps", it.AttacksPerSecond, false)
		weapon("Critical Strike Chance", "crit", it.CritChance, false)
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
	add("Item level", "misc_filters", "ilvl", float64(it.Level), s.exactSearch() && it.Rarity != "Unique" && levelCap(category) > 1)
	add("Quality", "misc_filters", "quality", float64(it.Quality), qualitySelected(it))
	// Six links decide the price of an item. Fewer can be added for a few
	// fusings, but the user can still search for a linked copy.
	if it.Links > 0 {
		limit := max(it.Links, maxLinks(category))
		r := s.property("Links", "socket_filters", "links", float64(it.Links), it.Links == 6)
		r.Range = &[2]float64{1, float64(limit)}
		if limit < 6 {
			r.HiddenBy = SecondaryProperty
		}
		s.Rows = append(s.Rows, r)
	}
	if it.Sockets == 6 && it.Links < 5 {
		add("Sockets", "socket_filters", "sockets", float64(it.Sockets), false)
	}
	for _, influence := range it.Influences {
		if name, ok := influenceNames[influence]; ok {
			s.Rows = append(s.Rows, Row{Label: it.Language.Text(name[0], name[1]), Kind: "pseudo", ids: []string{influenceID(influence)}, Better: 1, Enabled: s.exactSearch()})
		}
	}
}

func maxLinks(category string) int {
	switch category {
	case "armour.chest", "weapon.twosword", "weapon.twomace", "weapon.twoaxe", "weapon.bow", "weapon.staff", "weapon.warstaff":
		return 6
	case "armour.helmet", "armour.gloves", "armour.boots", "weapon.rod":
		return 4
	}
	return 3
}

func influenceID(name string) string { return "pseudo.pseudo_has_" + name + "_influence" }

var influenceNames = map[string][2]string{
	"shaper": {"Shaper Influence", "Влияние Создателя"}, "elder": {"Elder Influence", "Влияние Древнего"},
	"crusader": {"Crusader Influence", "Влияние Крестоносца"}, "hunter": {"Hunter Influence", "Влияние Охотника"},
	"redeemer": {"Redeemer Influence", "Влияние Избавительницы"}, "warlord": {"Warlord Influence", "Влияние Вождя"},
}

var russianLabel = map[string]string{
	"aps": "Атак в секунду", "crit": "Шанс критического удара", "block": "Шанс блока", "ward": "Барьер",
	"gem_level": "Уровень камня", "map_tier": "Уровень карты",
	"dps": "Общий DPS", "pdps": "Физический DPS", "edps": "Стихийный DPS",
	"ar": "Броня", "ev": "Уклонение", "es": "Энергетический щит",
	"ilvl": "Уровень предмета", "quality": "Качество", "sockets": "Гнёзда", "links": "Связи",
}
