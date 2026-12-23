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
	"net/http/cookiejar"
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

const ScoutHost = "api.poe2scout.com"
const endpoint = "https://" + ScoutHost + "/poe2/Leagues"

var ErrLimited = errors.New("market rate limit")
var ErrDenied = errors.New("market access denied")
var ErrNoPrice = errors.New("no matching market price")

type Client struct {
	http                            http.Client
	offerSlot                       chan struct{}
	listings                        map[listingKey]cachedListing
	disableFetchCache               bool
	historyPath                     string
	mu                              sync.Mutex
	nextRequest, retry, searchPause time.Time
	limits                          [rateEndpoints]rateState
	limitExtra                      time.Duration
	guardDisabled                   bool
}

func New() *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{offerSlot: make(chan struct{}, 1), limitExtra: DefaultLimitExtra, http: http.Client{
		Jar:           listingCookies{jar},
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
	return 0
}
func (c *Client) get(ctx context.Context, path string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, scout, requestPolicy{throttle: path != ""}, 1<<20, target)
}

type requestPolicy struct {
	throttle bool
	onOffer  func(OfferRequest)
	ping     *RequestTiming
	count    int
}

// Each provider has its own client and rate limit. Allow the first page
// immediately after a search while still respecting Retry-After.
func (c *Client) do(req *http.Request, endpoint RateEndpoint, policy requestPolicy, limit int64, target any) error {
	c.mu.Lock()
	now := time.Now()
	c.updateRetry(now)
	// Recheck under the reservation lock after waitOffer. Hover, Refresh
	// and pins must all obey the same limits, even when racing each other.
	if !c.requestLimit(endpoint).Until.IsZero() || policy.throttle && now.Before(c.nextRequest) {
		c.mu.Unlock()
		return ErrLimited
	}
	if policy.throttle {
		c.nextRequest = now.Add(time.Second)
	}
	c.reserveLimits(endpoint, now)
	c.mu.Unlock()
	req.Header.Set("User-Agent", version.HTTPUserAgent)
	req.Header.Set("Accept", "application/json")
	if policy.onOffer != nil {
		policy.onOffer(OfferRequest{Endpoint: endpoint, Host: req.URL.Host, Started: time.Now(), Count: policy.count})
	}
	var resp *http.Response
	var err error
	if policy.ping != nil {
		client := c.pingClient()
		defer client.CloseIdleConnections()
		resp, err = policy.ping.send(&client, req)
	} else {
		resp, err = c.http.Do(req)
	}
	if err != nil {
		if endpoint != scout {
			c.saveLimitHistory()
		}
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	localStart := time.Now()
	c.recordLimits(endpoint, resp, localStart)
	if endpoint != scout {
		c.saveLimitHistory()
	}
	if policy.ping != nil {
		policy.ping.Local = time.Since(localStart)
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
	started := time.Now()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if policy.ping != nil {
		policy.ping.Download = time.Since(started)
		policy.ping.Total += policy.ping.Download
	}
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return errors.New("market response too large")
	}
	started = time.Now()
	err = json.Unmarshal(data, target)
	if policy.ping != nil {
		policy.ping.Local += time.Since(started)
	}
	return err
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
