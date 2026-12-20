package trade

import (
	"strings"

	"github.com/ward-sentry/GoOrb/internal/item"
)

// Exact item selection is independent of the ±10% / Exact roll buttons.
func exactPreset(it item.Item) bool {
	if it.Unidentified || it.Rarity == "Normal" || it.Name == "Mageblood" {
		return true
	}
	switch it.Category() {
	case "Flask", "Map", "TowerAugment", "Relic", "ExpeditionLogbook", "AssassinCoin":
		return it.Rarity != "Unique"
	}
	return false
}

func (s *Search) initScope() {
	it := s.Item
	category := s.Category()
	s.SameBase = category != "" && category != "map" && (exactPreset(it) || category == "flask.charm" || it.Base == "Trarthan Cannon")
	switch {
	case it.Rarity == "Currency" || it.MapTier != 0 || it.Category() == "Map" || it.Sanctified:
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

func (s Search) rarity() string {
	it := s.Item
	switch it.Rarity {
	case "Magic":
		if s.Category() == "jewel" || it.Unidentified {
			return "magic"
		}
		return "nonunique"
	case "Rare":
		return "nonunique"
	}
	return strings.ToLower(it.Rarity)
}

func (s Search) excludeMirrored() bool {
	it := s.Item
	return !it.Mirrored && (it.Rarity == "Normal" || it.Rarity == "Magic" || it.Rarity == "Rare")
}

func (s Search) excludeSanctified() bool {
	return s.excludeMirrored() && !s.Item.Sanctified && s.Corruption == Uncorrupted
}

func physicalWeapon(it item.Item) bool {
	switch categoryFor(it) {
	case "weapon.onesword", "weapon.twosword", "weapon.oneaxe", "weapon.twoaxe",
		"weapon.onemace", "weapon.twomace", "weapon.bow", "weapon.warstaff",
		"weapon.crossbow", "weapon.spear", "weapon.flail", "weapon.trap":
		return true
	}
	return false
}

func qualitySelected(it item.Item) bool {
	switch it.Category() {
	case "Charm":
		return it.Quality >= 10
	case "Flask":
		return it.Quality > 20
	}
	c := categoryFor(it)
	return it.Quality > 20 && it.Rarity != "Rare" && (strings.HasPrefix(c, "weapon.") || strings.HasPrefix(c, "armour."))
}

func (s *Search) selectUniqueRolls() {
	var visible []*Row
	for i := range s.Rows {
		r := &s.Rows[i]
		if !r.Available() || r.Kind == "rune" || r.Secondary() && !r.Enabled {
			continue
		}
		if r.Variant || r.Range != nil && r.Range[0] < r.Range[1] || r.Enabled {
			visible = append(visible, r)
		}
	}
	if len(visible) <= 3 {
		for _, r := range visible {
			r.Enabled = true
		}
	}
}

// The same totals drive the request, imported listings and side-by-side rolls.
// Count each source once, even when it has multiple possible trade IDs.
type statTotals struct {
	life, strength, elemental, chaos, speed float64
	speedExplicit, chaosNonRune             bool
}

func (t *statTotals) add(m item.Mod) {
	if len(m.IDs) == 0 || m.Value == nil {
		return
	}
	v := *m.Value
	if m.Invert {
		v = -v
	}
	_, id, _ := strings.Cut(m.IDs[0], ".stat_")
	switch id {
	case "3299347043":
		t.life += v
	case "4080418644", "538848803", "1535626285", "1379411836", "2897413282":
		t.strength += v
	case "3372524247", "4220027924", "1671376347":
		t.elemental += v
	case "2915988346", "3441501978", "4277795662":
		t.elemental += 2 * v
	case "2901986750":
		t.elemental += 3 * v
	case "3393628375", "378817135", "3465022881":
		t.elemental += v
		fallthrough
	case "2923486259":
		t.chaos += v
		t.chaosNonRune = t.chaosNonRune || m.Kind != "rune"
	case "2250533757":
		t.speed += v
		t.speedExplicit = t.speedExplicit || m.Kind != "implicit"
	}
}

const (
	totalLife      = "pseudo.pseudo_total_life"
	totalElemental = "pseudo.pseudo_total_elemental_resistance"
	totalChaos     = "pseudo.pseudo_total_chaos_resistance"
	totalSpeed     = "pseudo.pseudo_increased_movement_speed"
)

func (s *Search) addTotals(t statTotals) {
	tr := s.Item.Language.Text
	add := func(id, label string, v float64) {
		if v > 0 {
			s.Rows = append(s.Rows, Row{Kind: "pseudo", Label: label + "  " + format(v), ids: []string{id}, value: &v, Better: 1, Enabled: true, AllowZeroMin: true})
		}
	}
	if t.life > 0 {
		add(totalLife, tr("Total maximum Life", "Всего здоровья"), t.life+2*t.strength)
	}
	add(totalElemental, tr("Total elemental resistance", "Сумма сопротивлений стихиям"), t.elemental)
	if t.chaosNonRune {
		add(totalChaos, tr("Total chaos resistance", "Сопротивление хаосу"), t.chaos)
	}
	if t.speedExplicit {
		add(totalSpeed, tr("Movement speed", "Скорость передвижения"), t.speed)
	}
}
