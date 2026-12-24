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
	link := "https://www.pathofexile.com/trade/search/" + url.PathEscape(league) + "?q=" + query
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
		name, discriminator := it.TradeType()
		q["type"] = typeQuery(name, discriminator)
	}
	if name := s.UniqueName(); name != "" {
		q["name"] = name
	}
	if discriminator := mapDiscriminator(it); discriminator != "" {
		if name := s.UniqueName(); name != "" {
			q["name"] = typeQuery(name, discriminator)
		}
		set("map_filters", "map_blighted", object{"option": strconv.FormatBool(it.Base == "Blighted Map")})
		set("map_filters", "map_uberblighted", object{"option": strconv.FormatBool(it.Base == "Blight-ravaged Map")})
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
	misc := func(key string, value bool) { set("misc_filters", key, object{"option": strconv.FormatBool(value)}) }
	if s.originSelected() {
		misc("fractured_item", it.Fractured)
		misc("synthesised_item", it.Synthesised)
	}
	if it.Rarity == "Unique" && s.Rarity == Unique {
		if it.Unidentified {
			misc("identified", false)
		}
		if it.Foulborn {
			misc("foulborn_item", true)
		}
		if it.Vestigial {
			misc("vestigial", true)
		}
	}
	and := []object{}
	stats := []object{}
	for _, r := range s.Rows {
		if !r.Enabled || !r.Available() {
			continue
		}
		b, err := r.bounds(it.Language)
		if err != nil {
			return nil, fmt.Errorf("%w — %s", err, r.Label)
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

func typeQuery(name, discriminator string) any {
	if discriminator == "" {
		return name
	}
	return object{"option": name, "discriminator": discriminator}
}

func mapDiscriminator(it item.Item) string {
	if name, discriminator := it.TradeType(); name == "Map" {
		return discriminator
	}
	return ""
}

func within(v float64, b object) bool {
	lo, hasMin := b["min"].(float64)
	hi, hasMax := b["max"].(float64)
	return (!hasMin || v >= lo) && (!hasMax || v <= hi)
}
