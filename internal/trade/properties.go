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

func equipmentSpans(it item.Item, factor float64) map[string]statSpan {
	if it.DPS == 0 && it.PhysicalDPS == 0 && it.ElementalDPS == 0 && it.Armour == 0 && it.Shield == 0 && it.Evasion == 0 {
		return nil
	}
	var phys, ele, speed, armour, evasion, shield propertyMods
	for _, m := range it.Mods {
		id := statID(m)
		if id == "" {
			continue
		}
		v := signedSpan(m)
		increase := func(props ...*propertyMods) {
			for _, p := range props {
				p.increased = p.increased.plus(v)
			}
		}
		switch id {
		case "1940865751":
			phys.flat = phys.flat.plus(v)
		case "1509134228":
			phys.increased = phys.increased.plus(v)
		case "210067635":
			speed.increased = speed.increased.plus(v)
		case "1037193709", "709508406", "3336890334":
			ele.flat = ele.flat.plus(v)
		case "3484657501", "809229260":
			armour.flat = armour.flat.plus(v)
		case "2144192055", "53045048":
			evasion.flat = evasion.flat.plus(v)
		case "3489782002", "4052037485":
			shield.flat = shield.flat.plus(v)
		case "1062208444", "2866361420":
			increase(&armour)
		case "124859000", "2106365538":
			increase(&evasion)
		case "4015621042":
			increase(&shield)
		case "3321629045":
			increase(&armour, &shield)
		case "2451402625":
			increase(&armour, &evasion)
		case "1999113824":
			increase(&evasion, &shield)
		case "3523867985":
			increase(&armour, &evasion, &shield)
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
		"ar": armour.bounds(float64(it.Armour), quality, factor),
		"ev": evasion.bounds(float64(it.Evasion), quality, factor),
		"es": shield.bounds(float64(it.Shield), quality, factor),
	}
}
