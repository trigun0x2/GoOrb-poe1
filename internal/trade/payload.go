package trade

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/item"
)

type object = map[string]any

// Numeric bounds are in Trade's sign convention, including inverted stats.
func (r Row) numericBounds(lang item.Language) (float64, float64, error) {
	b := [2]float64{math.Inf(-1), math.Inf(1)}
	for k, str := range [...]string{r.Min, r.Max} {
		if str == "" {
			continue
		}
		v, err := strconv.ParseFloat(str, 64)
		if err != nil || math.IsNaN(v) || math.Abs(v) > 1e9 {
			return 0, 0, errors.New(lang.Text("Invalid number", "Некорректное число"))
		}
		b[k] = v
	}
	if b[0] > b[1] {
		return 0, 0, errors.New(lang.Text("Min exceeds max", "Минимум больше максимума"))
	}
	if r.Invert {
		return -b[1], -b[0], nil
	}
	return b[0], b[1], nil
}

func (r Row) bounds(lang item.Language) (object, error) {
	lo, hi, err := r.numericBounds(lang)
	if err != nil {
		return nil, err
	}
	b := object{}
	if !math.IsInf(lo, -1) {
		b["min"] = lo
	}
	if !math.IsInf(hi, 1) {
		b["max"] = hi
	}
	return b, nil
}

func ValidateLeague(league string) error {
	if league == "" || strings.TrimSpace(league) != league || len(league) > 100 ||
		strings.ContainsAny(league, "/\\?#") || strings.IndexFunc(league, unicode.IsControl) >= 0 ||
		league == "." || league == ".." {
		return errors.New("invalid league")
	}
	return nil
}

func (s Search) URL(league string) (string, error) {
	if err := ValidateLeague(league); err != nil {
		return "", errors.New(s.Item.Language.Text(err.Error(), "Некорректная лига"))
	}
	data, err := s.Payload()
	if err != nil {
		return "", err
	}
	query := strings.ReplaceAll(url.QueryEscape(string(data)), "+", "%20")
	link := "https://www.pathofexile.com/trade2/search/poe2/" + url.PathEscape(league) + "?q=" + query
	if len(link) > 8000 {
		return "", errors.New(s.Item.Language.Text("URL too long — select fewer filters", "Слишком длинная ссылка. Убери часть фильтров"))
	}
	return link, nil
}

// Payload contains only the effective filters, in ascending price order.
func (s Search) Payload() ([]byte, error) {
	it := s.Item
	if !s.HasTradeName() {
		return nil, errors.New(it.Language.Text("No English name in the catalogue", "Нет английского названия в справочнике"))
	}
	groups := map[string]object{}
	set := func(group, key string, value any) {
		if groups[group] == nil {
			groups[group] = object{"filters": object{}}
		}
		groups[group]["filters"].(object)[key] = value
	}
	q := object{"status": object{"option": s.Mode.Normalize()}, "filters": groups}
	if s.PriceCurrency != "" {
		set("trade_filters", "price", object{"option": s.PriceCurrency})
	}
	if category := s.Category(); category != "" && !s.SameBase {
		set("type_filters", "category", object{"option": category})
	} else {
		q["type"] = it.Base
	}
	if name := s.UniqueName(); name != "" {
		q["name"] = name
	}
	if s.CanFilterRarity() && s.Rarity != AnyRarity {
		set("type_filters", "rarity", object{"option": s.Rarity})
	}
	if s.Corruption == NotTwiceCorrupted {
		set("misc_filters", "twice_corrupted", object{"option": "false"})
	} else if s.Corruption != AnyCorruption {
		set("misc_filters", "corrupted", object{"option": strconv.FormatBool(s.Corruption == Corrupted)})
	}
	if s.excludeMirrored() {
		set("misc_filters", "mirrored", object{"option": "false"})
	}
	if s.excludeSanctified() {
		set("misc_filters", "sanctified", object{"option": "false"})
	}
	if s.excludeFractured() {
		set("misc_filters", "fractured_item", object{"option": "false"})
	}
	and := []object{}
	stats := []object{}
	if s.excludeCannon() {
		stats = append(stats, object{"type": "not", "filters": []object{{"id": cannonID}}})
	}
	var presence map[string]bool
	for _, r := range s.Rows {
		if !r.Enabled || !r.Available() {
			continue
		}
		b, err := r.bounds(it.Language)
		if err != nil {
			return nil, fmt.Errorf("%w — %s", err, r.Label)
		}
		// Trade has one pair of bounds per ID. Validate each local range
		// above, then ask for the shared stat once without numeric bounds.
		if r.Local() {
			id := r.ids[0]
			if presence == nil {
				presence = make(map[string]bool)
			}
			if !presence[id] {
				and = append(and, object{"id": id, "value": object{}})
				presence[id] = true
			}
			continue
		}
		if r.key == duplicatesKey {
			group, err := s.duplicateFilter(b)
			if err != nil {
				return nil, err
			}
			if group != nil {
				stats = append(stats, group)
			}
			continue
		}
		if r.group != "" {
			if len(b) > 0 {
				set(r.group, r.key, b)
			}
			continue
		}
		var options []object
		for _, id := range r.filterIDs() {
			options = append(options, object{"id": id, "value": b})
		}
		if len(options) == 1 {
			and = append(and, options[0])
		} else {
			stats = append(stats, object{"type": "count", "value": object{"min": 1}, "filters": options})
		}
	}
	q["stats"] = append([]object{{"type": "and", "filters": and}}, stats...)
	return json.Marshal(object{"query": q, "sort": object{"price": "asc"}})
}
