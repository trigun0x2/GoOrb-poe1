package trade

import (
	"fmt"
	"math"

	"github.com/ward-sentry/GoOrb/internal/item"
)

// Keys come from the bilingual dictionary. Distinct keys keep e.g. fire
// and physical damage separate even when Trade assigns the same stat ID.
var componentLabels = map[string][2]string{
	"recoupChance": {"Recoup chance", "Шанс восполнения"},
	"recoupSpeed":  {"Recoup speed", "Скорость восполнения"},
	"flaskCost":    {"Flask charges spent", "Расход зарядов флакона"},
	"bowDamage":    {"Bow damage from recovery", "Урон лука от восстановления"},
	"critRate":     {"Crit chance per second", "Шанс крита в секунду"},
	"critCap":      {"Crit chance cap", "Предел шанса крита"},
	"guard":        {"Runic Ward as Guard", "Барьер в оборону"},
	"guardTime":    {"Guard duration", "Длительность обороны"},
	"power":        {"Required Power", "Порог угрозы"},
	"ferocityTime": {"Ferocity duration", "Длительность ярости"},
	"physMin":      {"Min physical damage", "Мин. физический урон"},
	"physMax":      {"Max physical damage", "Макс. физический урон"},
	"physPerMin":   {"Min physical per face", "Мин. физ. за лицо"},
	"physPerMax":   {"Max physical per face", "Макс. физ. за лицо"},
	"fireMin":      {"Min fire damage", "Мин. урон огнём"},
	"fireMax":      {"Max fire damage", "Макс. урон огнём"},
	"firePerMin":   {"Min fire per face", "Мин. огнём за лицо"},
	"firePerMax":   {"Max fire per face", "Макс. огнём за лицо"},
	"ruby":         {"Ruby jewels", "Рубиновые самоцветы"},
	"emerald":      {"Emerald jewels", "Изумрудные самоцветы"},
	"sapphire":     {"Sapphire jewels", "Сапфировые самоцветы"},
}

func (s *Search) addParts(m item.Mod, source string) {
	for i, part := range m.Parts {
		roll := m.Rolls[i]
		label := componentLabels[part]
		unit, better := "", 1
		switch part {
		case "recoupChance", "recoupSpeed", "flaskCost", "bowDamage", "critRate", "critCap", "guard":
			unit = "%"
		case "guardTime", "ferocityTime":
			unit = s.Item.Language.Text(" s", " с")
		}
		switch part {
		case "power", "flaskCost":
			better = -1
		}
		r := Row{
			Label:      s.Item.Language.Text(label[0], label[1]) + "  " + format(roll.Value) + unit,
			SourceText: m.Raw, Source: source, Kind: m.Kind, Tier: m.Tier, Section: m.Section,
			Variant: s.Item.Variant(m),
			part:    part, ids: m.IDs, value: &roll.Value, Better: better,
			Decimal: math.Trunc(roll.Value) != roll.Value, AllowZeroMin: roll.Value > 0,
		}
		if roll.Range != nil {
			span := spanOf(item.Mod{Value: r.value, Rolls: []item.Roll{roll}})
			r.Range = &[2]float64{span.low, span.high}
		}
		s.Rows = append(s.Rows, r)
	}
}

func (x *Listing) addParts(id string, m item.Mod) {
	if x.parts == nil {
		x.parts = make(map[string][]map[string]float64)
	}
	values := make(map[string]float64, len(m.Parts))
	for i, part := range m.Parts {
		values[part] = m.Rolls[i].Value
	}
	// At 100% the game omits the percentage from the Guard description.
	if _, ok := values["guardTime"]; ok && len(values) == 1 {
		values["guard"] = 100
	}
	x.parts[id] = append(x.parts[id], values)
}

// One occurrence must satisfy every selected component of that stat.
// Never combine the high rolls of two different modifiers.
type componentBound struct {
	part   string
	bounds object
}

type componentBounds map[string][]componentBound

func (s Search) localBounds() (componentBounds, error) {
	var filters componentBounds
	for _, r := range s.Rows {
		if !r.Enabled || !r.Local() {
			continue
		}
		b, err := r.bounds(s.Item.Language)
		if err != nil {
			return nil, fmt.Errorf("%w — %s", err, r.Label)
		}
		if filters == nil {
			filters = make(componentBounds)
		}
		id := r.ids[0]
		filters[id] = append(filters[id], componentBound{r.part, b})
	}
	return filters, nil
}

func (f componentBounds) matches(x Listing) bool {
	for id, bounds := range f {
		found := false
		for _, values := range x.parts[id] {
			found = true
			for _, b := range bounds {
				v, ok := values[b.part]
				if !ok || !within(v, b.bounds) {
					found = false
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func within(v float64, b object) bool {
	lo, hasMin := b["min"].(float64)
	hi, hasMax := b["max"].(float64)
	return (!hasMin || v >= lo) && (!hasMax || v <= hi)
}

// Refine leaves the server response untouched so that other pins and
// subsequent edits can reuse all fetched rows with the same Trade URL.
func (s Search) Refine(rows []Listing) []Listing {
	filters, err := s.localBounds()
	if err != nil {
		return nil
	}
	if len(filters) == 0 {
		return rows
	}
	var hits []Listing
	for _, x := range rows {
		if filters.matches(x) {
			hits = append(hits, x)
		}
	}
	return hits
}
