package trade

import (
	"github.com/ward-sentry/GoOrb/internal/item"
)

// A source can represent more than one total. Hide it only after every
// corresponding filter has been created.
type contribution struct {
	row     int
	targets []string
}

const (
	totalFire         = "pseudo.pseudo_total_fire_resistance"
	totalCold         = "pseudo.pseudo_total_cold_resistance"
	totalLightning    = "pseudo.pseudo_total_lightning_resistance"
	totalAllRes       = "pseudo.pseudo_total_all_elemental_resistances"
	totalES           = "pseudo.pseudo_total_energy_shield"
	increasedES       = "pseudo.pseudo_increased_energy_shield"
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

// The same mapping drives the clipboard and listing totals. Each source
// contributes to the listed stats exactly once.
var totalSources = map[string][]string{
	"3299347043": {totalLife}, "1050105434": {totalMana},
	"4080418644": {totalStrength}, "3261801346": {totalDexterity}, "328541901": {totalIntelligence},
	"538848803": {totalStrength, totalDexterity}, "1535626285": {totalStrength, totalIntelligence},
	"2300185227": {totalDexterity, totalIntelligence},
	"1379411836": {totalAllAttrs, totalStrength, totalDexterity, totalIntelligence},
	"2897413282": {totalAllAttrs, totalStrength, totalDexterity, totalIntelligence},
	"3489782002": {totalES}, "4052037485": {totalES}, "2482852589": {increasedES},
	"3372524247": {totalFire}, "4220027924": {totalCold}, "1671376347": {totalLightning},
	"2915988346": {totalFire, totalCold}, "3441501978": {totalFire, totalLightning},
	"4277795662": {totalCold, totalLightning}, "2901986750": {totalFire, totalCold, totalLightning},
	"3393628375": {totalCold, totalChaos}, "378817135": {totalFire, totalChaos},
	"3465022881": {totalLightning, totalChaos}, "2923486259": {totalChaos},
	"2250533757": {totalSpeed},
}

type statTotals struct {
	raw                         map[string]statSpan
	speedExplicit, chaosNonRune bool
}

func (t *statTotals) add(m item.Mod) []string {
	ids := totalSources[statID(m)]
	if len(ids) == 0 {
		return nil
	}
	if t.raw == nil {
		t.raw = make(map[string]statSpan)
	}
	v := signedSpan(m)
	for _, id := range ids {
		t.raw[id] = t.raw[id].plus(v)
		switch id {
		case totalChaos:
			t.chaosNonRune = t.chaosNonRune || m.Kind != "rune"
		case totalSpeed:
			t.speedExplicit = t.speedExplicit || m.Kind != "implicit"
		}
	}
	if v.value <= 0 {
		return nil
	}
	return ids
}

func (t statTotals) value(id string) statSpan {
	switch id {
	case totalLife:
		return t.raw[totalLife].plus(t.raw[totalStrength].times(2))
	case totalMana:
		return t.raw[totalMana].plus(t.raw[totalIntelligence].times(2))
	case totalElemental:
		return t.raw[totalFire].plus(t.raw[totalCold]).plus(t.raw[totalLightning])
	case totalAllRes:
		v := t.raw[totalFire]
		for _, k := range []string{totalCold, totalLightning} {
			if t.raw[k].value < v.value {
				v = t.raw[k]
			}
		}
		return v
	}
	return t.raw[id]
}

func (s *Search) addTotals(t statTotals, sources []contribution) {
	if len(t.raw) == 0 {
		return
	}
	present := make(map[string]bool)
	tr := s.Item.Language.Text
	add := func(id, label string, enabled bool, reason HideReason) {
		v := t.value(id)
		if v.value <= 0 {
			return
		}
		present[id] = true
		s.Rows = append(s.Rows, Row{Kind: "pseudo", Label: label + "  " + format(v.value), ids: []string{id},
			value: &v.value, Range: &[2]float64{v.low, v.high}, Better: 1, Enabled: enabled, HiddenBy: reason,
			AllowZeroMin: true, perfectOnly: v.fracturedT1})
	}
	add(totalElemental, tr("Total elemental resistance", "Сумма сопротивлений стихиям"), true, Visible)
	add(totalES, tr("Total maximum Energy Shield", "Всего энергетического щита"), false, Visible)
	add(increasedES, tr("Increased maximum Energy Shield", "Увеличение энергетического щита"), false, Visible)
	add(totalAllRes, tr("All elemental resistances", "Все сопротивления стихиям"), false, SecondaryProperty)
	fire, cold, light := t.raw[totalFire].value, t.raw[totalCold].value, t.raw[totalLightning].value
	switch {
	case fire > max(cold, light):
		add(totalFire, tr("Total fire resistance", "Сопротивление огню"), false, SecondaryProperty)
	case cold > max(fire, light):
		add(totalCold, tr("Total cold resistance", "Сопротивление холоду"), false, SecondaryProperty)
	case light > max(fire, cold):
		add(totalLightning, tr("Total lightning resistance", "Сопротивление молнии"), false, SecondaryProperty)
	}
	// Secondary resistance rows alone cannot replace the original lines.
	for _, id := range []string{totalFire, totalCold, totalLightning} {
		present[id] = present[totalElemental]
	}
	chaosReason := SecondaryProperty
	if t.chaosNonRune {
		chaosReason = Visible
	}
	add(totalChaos, tr("Total chaos resistance", "Сопротивление хаосу"), t.chaosNonRune, chaosReason)
	str, dex, intel := t.raw[totalStrength].value, t.raw[totalDexterity].value, t.raw[totalIntelligence].value
	if t.raw[totalAllAttrs].value > 0 && str == dex && dex == intel {
		add(totalAllAttrs, tr("All attributes", "Все характеристики"), false, Visible)
		present[totalStrength], present[totalDexterity], present[totalIntelligence] = true, true, true
	} else {
		low := min(str, dex, intel)
		attribute := func(id, label string) {
			reason := Visible
			if low > 0 && low < 0.3*max(str, dex, intel) && t.raw[id].value == low {
				reason = MinorContribution
			}
			add(id, label, false, reason)
		}
		attribute(totalStrength, tr("Total Strength", "Всего силы"))
		attribute(totalDexterity, tr("Total Dexterity", "Всего ловкости"))
		attribute(totalIntelligence, tr("Total Intelligence", "Всего интеллекта"))
		present[totalAllAttrs] = present[totalStrength] && present[totalDexterity] && present[totalIntelligence]
	}
	if t.raw[totalLife].value > 0 {
		add(totalLife, tr("Total maximum Life", "Всего здоровья"), true, Visible)
	}
	if t.raw[totalMana].value > 0 {
		add(totalMana, tr("Total maximum Mana", "Всего маны"), false, Visible)
	}
	add(totalSpeed, tr("Movement speed", "Скорость передвижения"), t.speedExplicit, Visible)

	for _, source := range sources {
		covered := true
		for _, id := range source.targets {
			if !present[id] {
				covered = false
				break
			}
		}
		if covered {
			s.Rows[source.row].HiddenBy = IncludedInTotal
		}
	}
}
