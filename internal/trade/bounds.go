package trade

import "math"

// RoundBound rounds outwards. Keep hundredths for small fractional stats
// so that moving a handle cannot narrow the requested interval.
func RoundBound(value, delta float64, decimal, upper bool) float64 {
	scale := 1.0
	if decimal && math.Abs(value) < 10 {
		scale = 100
	}
	target := value - delta
	if upper {
		target = value + delta
	}
	units := target * scale
	nearest := math.Round(units)
	if math.Abs(units-nearest) < 1e-9 {
		return nearest/scale + 0
	}
	if upper {
		return math.Ceil(units)/scale + 0
	}
	return math.Floor(units)/scale + 0
}

// Keep the raw range intact for perfect-roll detection and preset resets.
func (r Row) Limits() (low, high float64, ok bool) {
	if r.Range == nil {
		return 0, 0, false
	}
	return RoundBound(r.Range[0], 0, r.Decimal, false), RoundBound(r.Range[1], 0, r.Decimal, true), true
}

// Tolerance is the base percentage for the automatic preset. Individual
// filters can narrow it further when the item supplies roll bounds.
func (s Search) Tolerance() int {
	if s.Item.Rarity == "Magic" && (s.Item.Corrupted || s.Item.Mirrored) {
		return 0
	}
	switch categoryFor(s.Item) {
	case "idol", "sanctum.relic":
		if s.exactSearch() {
			return 0
		}
	case "map":
		return 10
	}
	if s.exactSearch() {
		return 2
	}
	return 10
}

func (s *Search) SetBounds(mode BoundMode) {
	s.Bounds = mode
	percent := float64(s.Tolerance())
	magicPerfect := s.Item.Rarity == "Magic" && (s.Category() == "jewel" || s.Category() == "idol")
	for i := range s.Rows {
		r := &s.Rows[i]
		if !r.Numeric() {
			continue
		}
		v := r.Original()
		if r.key == "ilvl" && (mode == BoundMin || mode == BoundSuggested) && s.exactSearch() && s.Item.Rarity != "Unique" {
			if cap := levelCap(categoryFor(s.Item)); cap > 1 {
				v = min(v, float64(cap))
			}
		}
		r.autoMin, r.autoMax = format(v), format(v)
		switch {
		case mode == BoundExact || r.Fixed:
			r.Min, r.Max = r.autoMin, r.autoMax
			continue
		case mode == BoundMin && r.Better < 0 && s.Item.BodyPart != "":
			// A drawback is selected by default. Accept the same or a smaller one.
			r.Min, r.Max = "", r.autoMax
			continue
		case mode == BoundMin:
			r.Min, r.Max = r.autoMin, ""
			continue
		case mode == BoundMax:
			r.Min, r.Max = "", r.autoMax
			continue
		case r.Better == 0 || r.key == "map_tier" || r.key == "gem_level":
			r.Min, r.Max = r.autoMin, r.autoMax
			continue
		}
		if r.key == "" || r.group == "map_filters" || r.group == "weapon_filters" || r.group == "armour_filters" {
			// Compare with the raw roll before precision rounding. Unique
			// tolerance uses the spread of possible rolls, not the value.
			v = *r.value
			b := r.Range
			spread := math.Abs(v)
			perfect := b == nil || r.Better > 0 && v >= b[1] || r.Better < 0 && v <= b[0]
			if s.Item.Rarity == "Unique" {
				spread = 0
				if !perfect {
					spread = b[1] - b[0]
				}
			}
			if r.noTolerance || (magicPerfect || r.perfectOnly) && perfect {
				spread = 0
			}
			delta := spread * percent / 100
			lo, hi := RoundBound(v, delta, r.Decimal, false), RoundBound(v, delta, r.Decimal, true)
			if low, high, ok := r.Limits(); ok {
				lo, hi = max(lo, low), min(hi, high)
			}
			r.autoMin, r.autoMax = format(lo), format(hi)
		}
		r.Min, r.Max = "", ""
		if r.Better > 0 {
			r.Min = r.autoMin
		} else {
			r.Max = r.autoMax
		}
	}
}
