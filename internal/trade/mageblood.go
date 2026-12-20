package trade

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

const (
	legacyPrefix  = "explicit.stat_264262054|"
	duplicatesKey = "legacy_duplicates"
)

func (s *Search) addLegacies() {
	for i := range s.Rows {
		r := &s.Rows[i]
		// Fixed implicits are identical on every belt.
		r.Enabled = r.Range != nil && r.Range[0] < r.Range[1]
	}
	counts := make(map[string]int)
	n := 0
	for _, m := range s.Item.Mods {
		if len(m.IDs) == 1 && strings.HasPrefix(m.IDs[0], legacyPrefix) {
			counts[m.IDs[0]]++
			n++
		}
	}
	if n == 4 {
		v := float64(n - len(counts))
		s.Rows = append(s.Rows, Row{
			key: duplicatesKey, group: "mageblood", Label: s.Item.Language.Text("Duplicates", "Повторы") + "  " + format(v),
			value: &v, Range: &[2]float64{0, 3}, Better: 1, Enabled: true,
		})
	}
	for _, m := range s.Item.Mods {
		if len(m.IDs) != 1 || counts[m.IDs[0]] == 0 {
			continue
		}
		label := m.Text
		count := counts[m.IDs[0]]
		if count > 1 {
			label += "  ×" + strconv.Itoa(count)
		}
		delete(counts, m.IDs[0])
		s.Rows = append(s.Rows, Row{Label: label, SourceText: m.Raw, Kind: m.Kind, ids: m.IDs,
			value: new(float64(count)), Fixed: true, Variant: true, Enabled: true})
	}
}

// Every Mageblood has four slots. Limiting the number of distinct options
// also works when the user deselects individual Legacies.
func (s Search) duplicateFilter(bounds object) (object, error) {
	var selected []string
	for _, r := range s.Rows {
		if r.Enabled && len(r.ids) == 1 && strings.HasPrefix(r.ids[0], legacyPrefix) {
			selected = append(selected, r.ids[0])
		}
	}
	distinct := object{}
	for k, v := range bounds {
		n := v.(float64)
		if n < 0 || n > 3 || math.Trunc(n) != n {
			return nil, errors.New(s.Item.Language.Text("Duplicates must be 0–3", "Число повторов должно быть от 0 до 3"))
		}
		if k == "max" {
			distinct["min"] = 4 - n
		} else if n > 0 {
			if float64(len(selected)) > 4-n {
				return nil, errors.New(s.Item.Language.Text("Too many different Legacies for this many duplicates", "Слишком много разных наследий для такого числа повторов"))
			}
			distinct["max"] = 4 - n
		}
	}
	if len(distinct) == 0 {
		return nil, nil
	}
	// With three required options, one of those three must occur twice.
	// The common case needs only three filters instead of the full pool.
	if distinct["max"] == 3.0 && len(selected) == 3 {
		var repeated []object
		for _, id := range selected {
			repeated = append(repeated, object{"id": id, "value": object{"min": 2}})
		}
		return object{"type": "count", "value": object{"min": 1}, "filters": repeated}, nil
	}
	options := make([]object, 0, 14)
	for id := 1; id <= 14; id++ {
		options = append(options, object{"id": legacyPrefix + strconv.Itoa(id), "value": object{"min": 1}})
	}
	return object{"type": "count", "value": distinct, "filters": options}, nil
}
