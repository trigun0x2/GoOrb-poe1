package trade

import (
	"github.com/ward-sentry/GoOrb/internal/item"
)

const skillThreshold = 19

func (s Search) selectModifier(m item.Mod, r Row) bool {
	if !r.Available() || r.Local() || categoryFor(s.Item) == "map" {
		return false
	}
	if s.exactSearch() {
		return exactModEnabled(s.Item, m, s.CraftBase)
	}
	return m.Kind == "skill" && r.Numeric() && r.Original() >= skillThreshold
}
func exactModEnabled(it item.Item, m item.Mod, craft bool) bool {
	if m.Kind == "implicit" {
		return (craft || it.Rarity == "Normal") && !it.Fractured
	}
	if craft {
		switch m.Kind {
		case "explicit":
			return !it.Fractured && m.Tier > 0 && m.Tier <= 2
		case "fractured", "enchant", "skill":
			return true
		default:
			return false
		}
	}
	if it.Rarity == "Normal" {
		return m.Kind == "enchant" && !m.CorruptionEnhancement || m.Kind == "skill"
	}
	switch categoryFor(it) {
	case "map.tablet", "sanctum.relic", "flask.charm":
		return true
	}
	return m.Kind == "fractured" || m.Kind == "explicit" && m.Tier > 0 && m.Tier <= 2 && !it.Fractured
}

func (s *Search) selectUniqueRolls(candidates []int) {
	var visible []*Row
	var choices []*Row
	for _, i := range candidates {
		r := &s.Rows[i]
		if !r.Available() || r.Local() || r.Kind == "implicit" || r.Kind == "rune" {
			continue
		}
		if r.Variant || r.Range != nil && r.Range[0] < r.Range[1] || r.Enabled {
			visible = append(visible, r)
		}
		if r.Variant {
			choices = append(choices, r)
		}
	}
	// A long list of ordinary rolls should not hide a small set of choices.
	if len(visible) > 3 {
		visible = choices
	}
	if len(visible) <= 3 {
		for _, r := range visible {
			r.Enabled = true
		}
	}
}
