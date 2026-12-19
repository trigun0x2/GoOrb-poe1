// Package market retrieves PoE2Scout estimates and optional seller listings.
// Scout quotes are aggregates, never individual offers.
package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"github.com/ward-sentry/GoOrb/internal/version"
)

const endpoint = "https://api.poe2scout.com/poe2/Leagues"

var ErrLimited = errors.New("market rate limit")
var ErrDenied = errors.New("market access denied")
var ErrNoPrice = errors.New("no matching market price")

type Client struct {
	http               http.Client
	mu                 sync.Mutex
	nextRequest, retry time.Time
}

func New() *Client {
	return &Client{http: http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func retryDelay(s string) time.Duration {
	if n, err := strconv.ParseUint(s, 10, 32); err == nil {
		return max(time.Second, time.Duration(n)*time.Second)
	}
	if when, err := http.ParseTime(s); err == nil {
		return max(time.Second, time.Until(when))
	}
	return time.Minute
}
func (c *Client) get(ctx context.Context, path string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, path != "", 1<<20, target)
}

// Each provider has its own client and rate limit. Allow the first page
// immediately after a search while still respecting Retry-After.
func (c *Client) do(req *http.Request, throttle bool, limit int64, target any) error {
	c.mu.Lock()
	now := time.Now()
	if now.Before(c.retry) || throttle && now.Before(c.nextRequest) {
		c.mu.Unlock()
		return ErrLimited
	}
	if throttle {
		c.nextRequest = now.Add(time.Second)
	}
	c.mu.Unlock()
	req.Header.Set("User-Agent", "GoOrb/"+version.Number+" (+https://github.com/ward-sentry/GoOrb)")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	delay := limitDelay(resp.Header)
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable && resp.Header.Get("Retry-After") != "" {
		delay = max(delay, retryDelay(resp.Header.Get("Retry-After")))
	}
	if delay > 0 {
		c.mu.Lock()
		until := time.Now().Add(delay)
		if until.After(c.retry) {
			c.retry = until
		}
		c.mu.Unlock()
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ErrDenied
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return ErrLimited
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("market HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return errors.New("market response too large")
	}
	return json.Unmarshal(data, target)
}

// A full window blocks the next call even if this response succeeded.
func limitDelay(h http.Header) time.Duration {
	var delay time.Duration
	for _, name := range strings.Split(h.Get("X-Rate-Limit-Rules"), ",") {
		if name == "" {
			continue
		}
		key := "X-Rate-Limit-" + strings.TrimSpace(name)
		limits := strings.Split(h.Get(key), ",")
		for i, raw := range strings.Split(h.Get(key+"-State"), ",") {
			var count, window, blocked, allowed, period, penalty uint32
			if n, _ := fmt.Sscanf(strings.TrimSpace(raw), "%d:%d:%d", &count, &window, &blocked); n != 3 {
				continue
			}
			delay = max(delay, time.Duration(blocked)*time.Second)
			if i >= len(limits) {
				continue
			}
			if n, _ := fmt.Sscanf(strings.TrimSpace(limits[i]), "%d:%d:%d", &allowed, &period, &penalty); n == 3 && window == period && allowed > 0 && count >= allowed {
				delay = max(delay, time.Duration(window)*time.Second)
			}
		}
	}
	return delay
}

func (c *Client) Current(ctx context.Context) ([]string, error) {
	var entries []struct {
		Value     string
		IsCurrent bool
	}
	if err := c.get(ctx, "", &entries); err != nil {
		return nil, err
	}
	var names, hardcore []string
	for _, e := range entries {
		if !e.IsCurrent || e.Value == "Standard" || e.Value == "Hardcore" {
			continue
		}
		if err := trade.ValidateLeague(e.Value); err != nil {
			return nil, err
		}
		group := &names
		if strings.HasPrefix(e.Value, "HC ") {
			group = &hardcore
		}
		if !slices.Contains(*group, e.Value) {
			*group = append(*group, e.Value)
		}
	}
	names = append(names, hardcore...)
	if len(names) == 0 || len(names) > 16 {
		return nil, errors.New("unexpected seasonal league list")
	}
	return names, nil
}

type Query struct{ League, Category, Name, Base string }

func Lookup(league string, it item.Item) Query {
	if !it.HasTradeName() {
		return Query{}
	}
	var category string
	switch it.Rarity {
	case "Unique":
		if it.Name == "" {
			return Query{}
		}
		switch it.Class {
		case "Rings", "Amulets", "Belts", "Charms":
			category = "accessory"
		case "Body Armours", "Boots", "Helmets", "Gloves", "Shields", "Foci", "Bucklers", "Targes", "Quivers":
			category = "armour"
		case "Life Flasks", "Mana Flasks", "Flasks":
			category = "flask"
		case "Jewels":
			category = "jewel"
		case "Waystones", "Tablets", "Tablet", "Precursor Tablets":
			category = "map"
		case "Relics":
			category = "sanctum"
		default:
			category = "weapon"
		}
	case "Currency":
		if it.GemLevel != 0 {
			return Query{}
		}
		category = "currency"
		switch {
		case strings.HasSuffix(it.Base, " Rune"):
			category = "runes"
		case strings.Contains(it.Base, "Essence of "):
			category = "essences"
		case strings.Contains(it.Class, "Fragments"):
			category = "fragments"
		}
	default:
		return Query{}
	}
	return Query{League: league, Category: category, Name: it.Name, Base: it.Base}
}

type Sample struct {
	Time     time.Time
	Price    float64
	Quantity int64
}
type Quote struct {
	Price    float64
	Quantity int64
	History  []Sample
	Fetched  time.Time
}

func validPrice(p float64) bool { return p > 0 && !math.IsInf(p, 0) }
func (c *Client) Price(ctx context.Context, q Query) (Quote, error) {
	if trade.ValidateLeague(q.League) != nil || q.Category == "" || q.Base == "" {
		return Quote{}, ErrNoPrice
	}
	kind, search := "Currencies", q.Base
	if q.Name != "" {
		kind, search = "Uniques", q.Name
	}
	params := url.Values{"category": {q.Category}, "search": {search}, "referenceCurrency": {"exalted"}}
	path := "/" + url.PathEscape(q.League) + "/" + kind + "/ByCategory?" + params.Encode()
	var data struct {
		Items []struct {
			Name, Type, Text string
			CurrentPrice     json.Number
			CurrentQuantity  json.Number
			PriceLogs        []struct {
				Time     time.Time
				Price    json.Number
				Quantity json.Number
			}
		}
	}
	if err := c.get(ctx, path, &data); err != nil {
		return Quote{}, err
	}
	var quote Quote
	matched := false
	for _, row := range data.Items {
		if q.Name != "" {
			if row.Name != q.Name || row.Type != q.Base {
				continue
			}
		} else if row.Text != q.Base {
			continue
		}
		if matched { // Cannot distinguish variants with identical names and bases.
			return Quote{}, ErrNoPrice
		}
		matched = true
		price, err := row.CurrentPrice.Float64()
		if err != nil || !validPrice(price) {
			continue
		}
		quote.Price = price
		quote.Quantity, _ = row.CurrentQuantity.Int64()
		quote.Fetched = time.Now()
		today := quote.Fetched.UTC().Truncate(24 * time.Hour)
		for _, p := range row.PriceLogs {
			v, err := p.Price.Float64()
			if err != nil || !validPrice(v) || p.Time.IsZero() {
				continue
			}
			// The first daily bucket can be a copy of the current quote.
			quantity, _ := p.Quantity.Int64()
			if p.Time.UTC().Truncate(24*time.Hour).Equal(today) && v == price && quantity == quote.Quantity {
				continue
			}
			quote.History = append(quote.History, Sample{p.Time, v, quantity})
			if len(quote.History) == 7 {
				break
			}
		}
	}
	if quote.Price == 0 {
		return Quote{}, ErrNoPrice
	}
	return quote, nil
}
