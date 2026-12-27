package trade

import (
	"github.com/ward-sentry/GoOrb/internal/item"
)

func (s Search) selectModifier(m item.Mod, r Row) bool {
	if !r.Available() || categoryFor(s.Item) == "map" {
		return false
	}
	if s.Item.BodyPart != "" {
		return r.Available() // The implicit modifiers are the whole item.
	}
	if s.exactSearch() {
		return exactModEnabled(s.Item, m, s.CraftBase)
	}
	// The size, the small passives and the notables define a cluster jewel.
	return categoryFor(s.Item) == "jewel.cluster" && s.Item.Rarity != "Unique" && (m.Kind == "enchant" || m.Kind == "explicit" && !r.Numeric())
}
func exactModEnabled(it item.Item, m item.Mod, craft bool) bool {
	if m.Kind == "implicit" {
		return (craft || it.Rarity == "Normal") && !it.Fractured
	}
	if craft {
		switch m.Kind {
		case "explicit":
			return !it.Fractured && m.Tier > 0 && m.Tier <= 2
		case "fractured", "enchant":
			return true
		default:
			return false
		}
	}
	if it.Rarity == "Normal" {
		return m.Kind == "enchant"
	}
	switch categoryFor(it) {
	case "tincture", "idol", "sanctum.relic":
		return true
	}
	return m.Kind == "fractured" || m.Kind == "explicit" && m.Tier > 0 && m.Tier <= 2 && !it.Fractured
}

func (s *Search) selectUniqueRolls(candidates []int) {
	var visible []*Row
	var choices []*Row
	for _, i := range candidates {
		r := &s.Rows[i]
		if !r.Available() || r.Kind == "implicit" {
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
