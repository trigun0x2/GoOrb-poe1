package market

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
)

// English names and metadata IDs from PoE2Scout and PoE2Wiki (items.metadata_id).
// Use the exact IDs in GGG's hourly digest, including the Gem/Gems distinction.
// Names without a mapped ID support manual rates only.
//
//go:embed exchange.tsv
var exchangeData string

var exchangeIDs = func() map[string]string {
	m := make(map[string]string)
	for line := range strings.SplitSeq(exchangeData, "\n") {
		name, id, _ := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		if name != "" {
			m[name] = id
		}
	}
	return m
}()

var Units = [3]string{"Exalted Orb", "Chaos Orb", "Divine Orb"}

func ExchangeItem(it item.Item) string {
	name := it.Base
	if it.Rarity == "Currency" && it.GemLevel > 0 {
		name += fmt.Sprintf(" (Level %d)", it.GemLevel)
	}
	if _, ok := exchangeIDs[name]; ok && (it.Rarity == "Currency" || it.Rarity == "Normal" || it.Rarity == "Gem") {
		return name
	}
	return ""
}
func HasHistoryID(name string) bool { return exchangeIDs[name] != "" }

type History struct {
	Hour  time.Time
	Rates map[string]map[string][3]float64
}

func (h History) HasRates(league, name string) bool {
	_, ok := h.Rates[league][exchangeIDs[name]]
	return ok
}

// ExaltedValue uses only the hourly market, never a user's manual quote.
func (h History) ExaltedValue(league, name string) float64 {
	if name == Units[0] {
		return 1
	}
	return h.Rates[league][exchangeIDs[name]][0]
}

type digest struct {
	Next    int64 `json:"next_change_id"`
	Markets []struct {
		League  string
		Pair    []string          `json:"market_pair"`
		Volumes map[string]uint64 `json:"volume_traded"`
	} `json:"markets"`
}

func (c *Client) Exchange(ctx context.Context, hour time.Time) (History, error) {
	ts := hour.UTC().Truncate(time.Hour).Unix()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://web.poecdn.com/api/currency-exchange/poe2/"+strconv.FormatInt(ts, 10), nil)
	if err != nil {
		return History{}, err
	}
	var d digest
	if err = c.do(req, RateExchange, requestPolicy{}, 24<<20, &d); err != nil {
		return History{}, err
	}
	if d.Next != ts+3600 || len(d.Markets) == 0 {
		return History{}, errors.New("exchange hour unavailable")
	}
	h := History{Hour: time.Unix(ts, 0).UTC(), Rates: make(map[string]map[string][3]float64)}
	for _, m := range d.Markets {
		if len(m.Pair) != 2 || m.League == "" {
			continue
		}
		for i, key := range m.Pair {
			other := m.Pair[1-i]
			if m.Volumes[key] == 0 || m.Volumes[other] == 0 {
				continue
			}
			for j, name := range Units {
				if other != exchangeIDs[name] {
					continue
				}
				if h.Rates[m.League] == nil {
					h.Rates[m.League] = make(map[string][3]float64)
				}
				rates := h.Rates[m.League][key]
				rates[j] = float64(m.Volumes[other]) / float64(m.Volumes[key])
				h.Rates[m.League][key] = rates
			}
		}
	}
	if len(h.Rates) == 0 {
		return History{}, errors.New("exchange data missing")
	}
	return h, nil
}

// A manual entry records a single direction. Buying a Divine for 321 Exalted
// is the same order as selling one Exalted for 1/321 Divine.
const ManualTTL = 30 * time.Minute

type Entry struct {
	Amount  float64
	Updated time.Time
}
type Book map[string]Entry

func direction(league, asset, unit string, buy bool) string {
	if buy {
		asset, unit = unit, asset
	}
	return league + "\t" + asset + "\t" + unit
}

var ErrInvalidPair = errors.New("invalid currency pair")
var ErrInvalidRatio = errors.New("enter a ratio such as 1:321")

func (b Book) Set(league, asset string, unit int, buy bool, text string, now time.Time) error {
	if _, ok := exchangeIDs[asset]; unit < 0 || unit >= len(Units) || asset == Units[unit] || !ok {
		return ErrInvalidPair
	}
	key := direction(league, asset, Units[unit], buy)
	text = strings.ReplaceAll(strings.TrimSpace(text), ",", ".")
	if text == "" {
		delete(b, key)
		return nil
	}
	a, d, _ := strings.Cut(text, ":")
	value, err := strconv.ParseFloat(strings.TrimSpace(a), 64)
	if d != "" && err == nil && validPrice(value) {
		var other float64
		other, err = strconv.ParseFloat(strings.TrimSpace(d), 64)
		value = other / value
	} else if strings.Contains(text, ":") {
		return ErrInvalidRatio
	}
	if err != nil || !validPrice(value) || value < 1e-9 || value > 1e9 {
		return errors.New("enter a positive rate or ratio")
	}
	if buy {
		value = 1 / value
	}
	b[key] = Entry{value, now}
	return nil
}
func (b Book) Prune(now time.Time) {
	for k, e := range b {
		if now.Before(e.Updated) || now.Sub(e.Updated) >= ManualTTL || !validPrice(e.Amount) {
			delete(b, k)
		}
	}
}

type Rate struct {
	Price, Equivalent float64
	ManualAt          time.Time
	Estimated, Best   bool
	Via               string
}

func (h History) price(b Book, league, asset string, unit int, buy bool, now time.Time) (float64, time.Time) {
	if asset == Units[unit] {
		return 1, time.Time{}
	}
	e := b[direction(league, asset, Units[unit], buy)]
	if age := now.Sub(e.Updated); age >= 0 && age < ManualTTL && validPrice(e.Amount) {
		if buy {
			return 1 / e.Amount, e.Updated
		}
		return e.Amount, e.Updated
	}
	return h.Rates[league][exchangeIDs[asset]][unit], time.Time{}
}

// Compare the proceeds of selling and the cost of buying in the same unit.
// Missing pairs are not zero-priced offers. Never rank self-exchange.
func (h History) Compare(b Book, league, asset string, base int, buy bool, now time.Time) [3]Rate {
	var result [3]Rate
	if base < 0 || base >= len(Units) || asset == Units[base] {
		return result
	}
	best, second := -1, -1
	for i, name := range Units {
		r := &result[i]
		r.Price, r.ManualAt = h.price(b, league, asset, i, buy, now)
		if !validPrice(r.Price) || name == asset {
			continue
		}
		conversion, stamp := h.price(b, league, name, base, buy, now)
		if !validPrice(conversion) {
			continue
		}
		r.Equivalent = r.Price * conversion
		r.Estimated = r.ManualAt.IsZero() || i != base && stamp.IsZero()
		if best < 0 || buy && r.Equivalent < result[best].Equivalent || !buy && r.Equivalent > result[best].Equivalent {
			second, best = best, i
		} else if second < 0 || buy && r.Equivalent < result[second].Equivalent || !buy && r.Equivalent > result[second].Equivalent {
			second = i
		}
	}
	if second >= 0 && math.Abs(result[best].Equivalent/result[second].Equivalent-1) > 0.0001 {
		result[best].Best = true
	}
	// Fill absent quotes through one *direct* market. These are conversions,
	// not competing listings, so they never enter the ranking above.
	for i, r := range result {
		if r.Price != 0 {
			continue
		}
		for _, j := range []int{base, 0, 1, 2} {
			via := result[j]
			if j == i || Units[j] == asset || via.Price == 0 || via.Via != "" {
				continue
			}
			multiplier, _ := h.price(b, league, Units[j], i, buy, now)
			if multiplier == 0 {
				continue
			}
			result[i] = Rate{Price: via.Price * multiplier, Equivalent: via.Equivalent, Estimated: true, Via: Units[j]}
			if i == base {
				result[i].Equivalent = result[i].Price
			}
			break
		}
	}
	return result
}
