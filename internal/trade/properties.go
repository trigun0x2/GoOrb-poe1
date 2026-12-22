package trade

import "github.com/ward-sentry/GoOrb/internal/item"

// Flat and percentage changes affect different stages of the displayed stat.
type propertyMods struct{ flat, increased statSpan }

func (p propertyMods) bounds(value, quality, factor float64) statSpan {
	target := value * factor
	out := statSpan{target, target, target, p.flat.fracturedT1 || p.increased.fracturedT1}
	current := 100 + p.increased.value
	if current <= 0 {
		return out
	}
	// Price the change from the observed roll. This keeps the displayed
	// number exact when both modifiers are fixed, including rounded DPS.
	project := func(flat, percent float64) float64 {
		change := target * (percent - p.increased.value) / current
		change += (flat - p.flat.value) * quality * factor * (100 + percent) / 100
		return target + change
	}
	out.low = project(p.flat.low, p.increased.low)
	out.high = project(p.flat.high, p.increased.high)
	return out
}

// Track the exact source rows while computing the displayed totals. Never
// suppress a modifier just because its ID also occurs on other equipment.
func equipmentSpans(it item.Item, factor float64) (map[string]statSpan, []HideReason) {
	covered := make([]HideReason, len(it.Mods))
	var phys, ele, speed, armour, evasion, shield, crit, block, ward, spirit propertyMods
	for i, m := range it.Mods {
		id := statID(m)
		if id == "" {
			continue
		}
		v := signedSpan(m)
		apply := func(p *propertyMods, present bool, flat bool) {
			if !present {
				return
			}
			switch p {
			case &phys, &ele, &speed:
				covered[i] = IncludedInDPS
			case &armour, &evasion, &shield, &block, &ward:
				covered[i] = IncludedInDefence
			default:
				covered[i] = IncludedInEquipment
			}
			if flat {
				p.flat = p.flat.plus(v)
			} else {
				p.increased = p.increased.plus(v)
			}
		}
		switch id {
		case "1940865751":
			apply(&phys, it.PhysicalDPS > 0, true)
		case "1509134228":
			apply(&phys, it.PhysicalDPS > 0, false)
		case "210067635":
			apply(&speed, it.AttacksPerSecond > 0, false)
		case "1037193709", "709508406", "3336890334":
			apply(&ele, it.ElementalDPS > 0, true)
		case "3484657501", "809229260":
			apply(&armour, it.Armour > 0, true)
		case "2144192055", "53045048":
			apply(&evasion, it.Evasion > 0, true)
		case "3489782002", "4052037485":
			apply(&shield, it.Shield > 0, true)
		case "1062208444", "2866361420":
			apply(&armour, it.Armour > 0, false)
		case "124859000", "2106365538":
			apply(&evasion, it.Evasion > 0, false)
		case "4015621042":
			apply(&shield, it.Shield > 0, false)
		case "3321629045":
			apply(&armour, it.Armour > 0, false)
			apply(&shield, it.Shield > 0, false)
		case "2451402625":
			apply(&armour, it.Armour > 0, false)
			apply(&evasion, it.Evasion > 0, false)
		case "1999113824":
			apply(&evasion, it.Evasion > 0, false)
			apply(&shield, it.Shield > 0, false)
		case "3523867985":
			apply(&armour, it.Armour > 0, false)
			apply(&evasion, it.Evasion > 0, false)
			apply(&shield, it.Shield > 0, false)
		case "2375316951":
			apply(&crit, it.CritChance > 0, false)
		case "518292764":
			apply(&crit, it.CritChance > 0, true)
		case "2481353198":
			apply(&block, it.Block > 0, false)
		case "3336230913", "774059442":
			apply(&ward, it.Ward > 0, true)
		case "1416406066", "3984865854":
			apply(&spirit, it.Spirit > 0, false)
		case "830161081":
			apply(&ward, it.Ward > 0, false)
		}
	}
	quality := 1 + float64(it.Quality)/100
	aps := it.AttacksPerSecond
	if aps <= 0 {
		aps = 1
	}
	attack := speed.bounds(aps, 1, 1)
	dps := func(p propertyMods, amount, q, f float64) statSpan {
		hit := p.bounds(amount/aps, q, f)
		return statSpan{amount * f, hit.low * attack.low, hit.high * attack.high, hit.fracturedT1 || attack.fracturedT1}
	}
	pdps, edps := dps(phys, it.PhysicalDPS, quality, factor), dps(ele, it.ElementalDPS, 1, 1)
	return map[string]statSpan{
		"pdps": pdps, "edps": edps, "dps": pdps.plus(edps),
		"ar":     armour.bounds(float64(it.Armour), quality, factor),
		"ev":     evasion.bounds(float64(it.Evasion), quality, factor),
		"es":     shield.bounds(float64(it.Shield), quality, factor),
		"spirit": spirit.bounds(float64(it.Spirit), 1, 1), "aps": attack, "crit": crit.bounds(it.CritChance, 1, 1),
		"block": block.bounds(float64(it.Block), 1, 1), "ward": ward.bounds(float64(it.Ward), quality, factor),
	}, covered
}
