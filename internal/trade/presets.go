package trade

import (
	"strings"

	"github.com/ward-sentry/GoOrb/internal/item"
)

// Item selection is independent of the numeric bound mode.
func exactPreset(it item.Item) bool {
	if it.Unidentified || it.Rarity == "Normal" {
		return true
	}
	switch categoryFor(it) {
	case "flask", "map", "tincture", "idol", "sanctum.relic", "heistmission.contract", "heistmission.blueprint":
		return it.Rarity != "Unique"
	}
	return it.Rarity != "Unique" && it.Category() == "ExpeditionLogbook"
}

func (s *Search) initScope() {
	it := s.Item
	category := s.Category()
	switch it.Rarity {
	case "Normal":
		s.Rarity = Normal
	case "Magic":
		s.Rarity = NonUnique
		if category == "jewel" || it.Unidentified {
			s.Rarity = Magic
		}
	case "Rare":
		s.Rarity = NonUnique
	case "Unique":
		s.Rarity = Unique
	}
	s.SameBase = category != "" && (exactPreset(it) || category == "jewel.cluster")
	switch {
	case it.BodyPart != "", it.Rarity == "Currency" || it.MapTier != 0 || it.Category() == "Map" || it.Rarity == "Divination Card" || it.Rarity == "Normal" && category == "":
		s.Corruption = AnyCorruption
	case !it.Corrupted:
		s.Corruption = Uncorrupted
	case it.Rarity == "Magic" && category == "jewel":
		s.Corruption = Corrupted
	case !it.TwiceCorrupted:
		// A once-corrupted check can include a clean item the buyer can corrupt.
		s.Corruption = NotTwiceCorrupted
	}
}

func (s Search) excludeMirrored() bool {
	it := s.Item
	return !it.Mirrored && (it.Rarity == "Normal" || it.Rarity == "Magic" || it.Rarity == "Rare")
}

func physicalWeapon(it item.Item) bool {
	switch categoryFor(it) {
	case "weapon.onesword", "weapon.twosword", "weapon.oneaxe", "weapon.twoaxe",
		"weapon.onemace", "weapon.twomace", "weapon.bow", "weapon.warstaff", "weapon.claw":
		return true
	}
	return false
}

func qualitySelected(it item.Item) bool {
	if it.Rarity == "Gem" {
		return it.Quality >= 16
	}
	c := categoryFor(it)
	return it.Quality > 20 && it.Rarity != "Rare" && (c == "flask" || strings.HasPrefix(c, "weapon.") || strings.HasPrefix(c, "armour."))
}

// Fractured and Synthesised bases have their own prices.
func (s Search) originSelected() bool {
	c := categoryFor(s.Item)
	return s.exactSearch() && s.Item.Rarity != "Unique" && craftable(c) && c != "flask"
}

// The interval is kept in item units until all contributions are summed.
type statSpan struct {
	value, low, high float64
	fracturedT1      bool
}

func spanOf(m item.Mod) statSpan {
	v := *m.Value
	out := statSpan{v, v, v, m.Kind == "fractured" && m.Tier == 1}
	if len(m.Rolls) == 0 {
		return out
	}
	var down, up float64
	for _, roll := range m.Rolls {
		if bounds := roll.Range; bounds != nil {
			down += max(0, roll.Value-min(bounds[0], bounds[1]))
			up += max(0, max(bounds[0], bounds[1])-roll.Value)
		}
	}
	// Damage ranges use the mean of two rolls. A fixed endpoint still
	// counts in the denominator even though it has no spread of its own.
	out.low -= down / float64(len(m.Rolls))
	out.high += up / float64(len(m.Rolls))
	return out
}

func (s statSpan) plus(v statSpan) statSpan {
	return statSpan{s.value + v.value, s.low + v.low, s.high + v.high, s.fracturedT1 || v.fracturedT1}
}

func (s statSpan) times(k float64) statSpan {
	return statSpan{s.value * k, min(s.low*k, s.high*k), max(s.low*k, s.high*k), s.fracturedT1}
}

func statID(m item.Mod) string {
	if len(m.IDs) == 0 || m.Value == nil {
		return ""
	}
	_, id, _ := strings.Cut(m.IDs[0], ".stat_")
	return id
}

func signedSpan(m item.Mod) statSpan {
	span := spanOf(m)
	if m.Invert {
		return span.times(-1)
	}
	return span
}
