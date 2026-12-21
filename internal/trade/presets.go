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
	switch categoryFor(it) {
	case "flask", "map", "map.tablet", "sanctum.relic":
		return it.Rarity != "Unique"
	}
	return it.Rarity != "Unique" && (it.Category() == "ExpeditionLogbook" || it.Category() == "AssassinCoin")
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

// Extra sockets add value even on uncorrupted crafting bases. Uniques
// can have their own socket counts, independent of the base type.
func socketsSelected(it item.Item) bool {
	if it.Rarity == "Normal" || it.Corrupted {
		return true
	}
	if it.Sockets < 2 || it.Rarity == "Unique" {
		return false
	}
	switch categoryFor(it) {
	case "armour.chest", "weapon.twosword", "weapon.twoaxe", "weapon.twomace",
		"weapon.bow", "weapon.crossbow", "weapon.staff", "weapon.warstaff", "weapon.talisman", "weapon.trap":
		return it.Sockets > 2
	case "armour.helmet", "armour.gloves", "armour.boots", "armour.focus", "armour.buckler",
		"armour.towershield", "armour.crestshield", "armour.targe", "weapon.onesword", "weapon.oneaxe",
		"weapon.onemace", "weapon.dagger", "weapon.spear", "weapon.flail", "weapon.wand", "weapon.sceptre":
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
	var choices []*Row
	for i := range s.Rows {
		r := &s.Rows[i]
		if !r.Available() || r.Local() || r.Kind == "implicit" || r.Kind == "rune" || r.Secondary() && !r.Enabled {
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

type statTotals struct {
	life, mana, strength, dexterity, intelligence, allAttrs statSpan
	elemental, chaos, speed                                 statSpan
	speedExplicit, chaosNonRune                             bool
}

func (t *statTotals) add(m item.Mod) bool {
	id := statID(m)
	if id == "" {
		return false
	}
	v := signedSpan(m)
	add := func(destinations ...*statSpan) {
		for _, dest := range destinations {
			*dest = dest.plus(v)
		}
	}
	switch id {
	case "3299347043":
		t.life = t.life.plus(v)
	case "1050105434":
		t.mana = t.mana.plus(v)
	case "4080418644":
		add(&t.strength)
	case "3261801346":
		add(&t.dexterity)
	case "328541901":
		add(&t.intelligence)
	case "538848803":
		add(&t.strength, &t.dexterity)
	case "1535626285":
		add(&t.strength, &t.intelligence)
	case "2300185227":
		add(&t.dexterity, &t.intelligence)
	case "1379411836", "2897413282":
		add(&t.allAttrs, &t.strength, &t.dexterity, &t.intelligence)
	case "3372524247", "4220027924", "1671376347":
		t.elemental = t.elemental.plus(v)
	case "2915988346", "3441501978", "4277795662":
		t.elemental = t.elemental.plus(v.times(2))
	case "2901986750":
		t.elemental = t.elemental.plus(v.times(3))
	case "3393628375", "378817135", "3465022881":
		t.elemental = t.elemental.plus(v)
		fallthrough
	case "2923486259":
		t.chaos = t.chaos.plus(v)
		t.chaosNonRune = t.chaosNonRune || m.Kind != "rune"
	case "2250533757":
		t.speed = t.speed.plus(v)
		t.speedExplicit = t.speedExplicit || m.Kind != "implicit"
	default:
		return false
	}
	return v.value > 0
}

const (
	totalLife         = "pseudo.pseudo_total_life"
	totalMana         = "pseudo.pseudo_total_mana"
	totalStrength     = "pseudo.pseudo_total_strength"
	totalDexterity    = "pseudo.pseudo_total_dexterity"
	totalIntelligence = "pseudo.pseudo_total_intelligence"
	totalAllAttrs     = "pseudo.pseudo_total_all_attributes"
	totalElemental    = "pseudo.pseudo_total_elemental_resistance"
	totalChaos        = "pseudo.pseudo_total_chaos_resistance"
	totalSpeed        = "pseudo.pseudo_increased_movement_speed"
)

func (s *Search) addTotals(t statTotals) {
	tr := s.Item.Language.Text
	add := func(id, label string, v statSpan, enabled bool) {
		if v.value > 0 {
			s.Rows = append(s.Rows, Row{
				Kind: "pseudo", Label: label + "  " + format(v.value), ids: []string{id},
				value: &v.value, Range: &[2]float64{v.low, v.high}, Better: 1,
				Enabled: enabled, AllowZeroMin: true, perfectOnly: v.fracturedT1,
			})
		}
	}
	add(totalElemental, tr("Total elemental resistance", "Сумма сопротивлений стихиям"), t.elemental, true)
	add(totalChaos, tr("Total chaos resistance", "Сопротивление хаосу"), t.chaos, t.chaosNonRune)
	if t.allAttrs.value > 0 && t.strength.value == t.dexterity.value && t.dexterity.value == t.intelligence.value {
		add(totalAllAttrs, tr("All attributes", "Все характеристики"), t.allAttrs, false)
	} else {
		start := len(s.Rows)
		add(totalStrength, tr("Total Strength", "Всего силы"), t.strength, false)
		add(totalDexterity, tr("Total Dexterity", "Всего ловкости"), t.dexterity, false)
		add(totalIntelligence, tr("Total Intelligence", "Всего интеллекта"), t.intelligence, false)
		low := min(t.strength.value, t.dexterity.value, t.intelligence.value)
		if low > 0 && low < 0.3*max(t.strength.value, t.dexterity.value, t.intelligence.value) {
			for i := start; i < len(s.Rows); i++ {
				s.Rows[i].covered = s.Rows[i].Original() == low
			}
		}
	}
	if t.life.value > 0 {
		add(totalLife, tr("Total maximum Life", "Всего здоровья"), t.life.plus(t.strength.times(2)), true)
	}
	if t.mana.value > 0 {
		add(totalMana, tr("Total maximum Mana", "Всего маны"), t.mana.plus(t.intelligence.times(2)), false)
	}
	add(totalSpeed, tr("Movement speed", "Скорость передвижения"), t.speed, t.speedExplicit)
}
