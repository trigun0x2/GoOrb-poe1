package trade

import (
	"github.com/ward-sentry/GoOrb/internal/item"
)

// HideReason describes the default presentation. Active filters and the
// comparison column are always accessible regardless of this recommendation.
type HideReason string

const (
	Visible             HideReason = ""
	FixedUnique         HideReason = "fixed unique"
	IncludedInDPS       HideReason = "included in damage"
	IncludedInDefence   HideReason = "included in defence"
	IncludedInEquipment HideReason = "included in equipment"
	IncludedInTotal     HideReason = "included in total"
	LowSkillLevel       HideReason = "low skill level"
	CommonAnointment    HideReason = "common anointment"
	UniqueRune          HideReason = "unique rune"
	MapModifier         HideReason = "map modifier"
	BaseModifier        HideReason = "crafting base modifier"
	SecondaryProperty   HideReason = "secondary property"
	MinorContribution   HideReason = "minor contribution"
	ExtraAffix          HideReason = "optional affix"
)

func (r Row) Secondary() bool { return r.HiddenBy != Visible }

func (s Search) modifierVisibility(m item.Mod, r Row, used HideReason) HideReason {
	it := s.Item
	category := categoryFor(it)
	if category == "map" && it.Rarity != "Unique" && m.Kind == "explicit" {
		return MapModifier
	}
	if !r.Available() || r.Variant {
		return Visible
	}
	if it.Rarity == "Unique" {
		switch m.Kind {
		case "rune":
			if it.Name == "Morior Invictus" || it.Name == "Darkness Enthroned" || m.IDs[0] == "rune.stat_1933674044" {
				return Visible
			}
			return UniqueRune
		case "implicit":
			if category == "jewel" || category == "map.tablet" {
				return Visible
			}
		}
	}
	if used != Visible {
		return used
	}
	if s.CraftBase && (m.Kind == "rune" || m.Kind == "implicit" && it.Fractured) {
		return BaseModifier
	}
	if !s.exactSearch() {
		if m.Kind == "skill" && r.Numeric() && r.Original() < skillThreshold {
			return LowSkillLevel
		}
		if ordinaryAnoint(it, m) {
			return CommonAnointment
		}
	}
	if it.Rarity == "Unique" && (m.Kind == "implicit" || m.Kind == "explicit") && r.Range == nil {
		return FixedUnique
	}
	return Visible
}
