package market

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/trade"
)

const (
	OfferTTL          = 5 * time.Minute
	maxQueueWait      = 1500 * time.Millisecond
	maxCachedListings = 512
)

var ErrQueueBusy = errors.New("trade request queue busy")

// OfferRequest reports a request after local pacing and limit checks. Never
// forward paths, query tokens, listing IDs or headers to the overlay.
type OfferRequest struct {
	Endpoint RateEndpoint
	Host     string
	Started  time.Time
	Count    int
}

type listingKey struct{ source, league, id string }
type cachedListing struct {
	row     trade.Listing
	fetched time.Time
}

// Offers holds a price-ordered search and the pages already loaded.
// Only the UI thread owns cached copies. Workers return a new slice on append.
type Offers struct {
	Rows       []trade.Listing
	Fetched    time.Time
	token      string
	ids        []string
	remaining  []string
	pageLoaded bool
	refresh    bool
	oldest     time.Time
}

// Reusing a row in another search must not renew its lifetime.
func (o Offers) Fresh() bool {
	return time.Since(o.Fetched) < OfferTTL && (o.oldest.IsZero() || time.Since(o.oldest) < OfferTTL)
}

func (o Offers) More() bool { return len(o.remaining) > 0 }

// PriceTime is the oldest visible listing snapshot. Fetched tracks the
// original search, which can be reused across multiple fresh fetches.
func (o Offers) PriceTime() time.Time {
	if !o.oldest.IsZero() {
		return o.oldest
	}
	return o.Fetched
}

// SearchOnly keeps the original query and IDs, including listings that
// disappeared before Fetch. The next check starts again at the first page.
func (o Offers) SearchOnly() Offers {
	if len(o.ids) == 0 && len(o.Rows) > 0 {
		return Offers{}
	}
	return Offers{Fetched: o.Fetched, token: o.token, ids: o.ids, remaining: o.ids}
}

func (c *Client) DisableFetchCache(disabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.disableFetchCache = disabled
	if disabled {
		c.listings = nil
	}
}
func (o Offers) Pending() bool { return o.More() && !o.pageLoaded }
func (o Offers) PageSize() int { return min(10, len(o.remaining)) }

// Advances compares snapshots shared by the main window and pins. A page
// can consume IDs without adding rows when listings have disappeared.
func (o Offers) Advances(old Offers) bool {
	if !o.Fetched.Equal(old.Fetched) {
		return o.Fetched.After(old.Fetched)
	}
	if len(o.remaining) != len(old.remaining) {
		return len(o.remaining) < len(old.remaining)
	}
	return len(o.Rows) > len(old.Rows)
}

// A slow response may be the first indication of a shared IP limit. Wait
// for its headers before starting a second search or page from another pin.
func (c *Client) beginOffer(ctx context.Context, deadline time.Time) error {
	select {
	case c.offerSlot <- struct{}{}:
		if err := ctx.Err(); err != nil {
			c.endOffer()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(deadline)):
		return ErrQueueBusy
	}
}

func (c *Client) endOffer() { <-c.offerSlot }

// A search needs one search slot and room for one fetch, while pagination
// only needs a fetch. Never queue through a penalty or a safety pause.
func (c *Client) waitOffer(ctx context.Context, endpoint RateEndpoint, deadline time.Time) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		now := time.Now()
		c.updateRetry(now)
		gate := c.requestLimit(endpoint)
		if !gate.Until.IsZero() {
			c.mu.Unlock()
			return ErrLimited
		}
		if !now.Before(deadline) || !c.nextRequest.Before(deadline) {
			c.mu.Unlock()
			return ErrQueueBusy
		}
		delay := c.nextRequest.Sub(now)
		if delay <= 0 {
			c.nextRequest = now.Add(time.Second)
			c.mu.Unlock()
			return nil
		}
		c.mu.Unlock()
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func ValidateSource(base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("listingsURL must be a base URL without credentials, query or fragment")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	localHTTP := u.Scheme == "http" && (host == "localhost" || net.ParseIP(host).IsLoopback())
	if u.Scheme != "https" && !localHTTP {
		return errors.New("listingsURL requires HTTPS or local HTTP")
	}
	return nil
}

var offerID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")
var errOffers = errors.New("invalid listing response")

// RefreshOffers bypasses cached listing details on an explicit refresh.
func (c *Client) RefreshOffers(ctx context.Context, base, league string, payload []byte, onRequest func(OfferRequest)) (Offers, error) {
	return c.searchOffers(ctx, base, league, payload, requestPolicy{onOffer: onRequest}, true)
}

// SearchOffers accepts priced rows directly or ordered IDs for a follow-up fetch.
func (c *Client) SearchOffers(ctx context.Context, base, league string, payload []byte, onRequest func(OfferRequest)) (Offers, error) {
	return c.searchOffers(ctx, base, league, payload, requestPolicy{onOffer: onRequest}, false)
}

func (c *Client) searchOffers(ctx context.Context, base, league string, payload []byte, policy requestPolicy, refresh bool) (Offers, error) {
	if err := ValidateSource(base); err != nil {
		return Offers{}, err
	}
	if err := trade.ValidateLeague(league); err != nil {
		return Offers{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/search/"+url.PathEscape(league), bytes.NewReader(payload))
	if err != nil {
		return Offers{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	var data struct {
		ID     string
		Result []json.RawMessage
	}
	deadline := time.Now().Add(maxQueueWait)
	if err := c.beginOffer(ctx, deadline); err != nil {
		return Offers{}, err
	}
	defer c.endOffer()
	if err := c.waitOffer(ctx, RateSearch, deadline); err != nil {
		return Offers{}, err
	}
	policy.jar = c.sessionJar(league)
	if err := c.do(req, RateSearch, policy, 2<<20, &data); err != nil {
		return Offers{}, err
	}
	if data.Result == nil || len(data.Result) > 100 {
		return Offers{}, errOffers
	}
	o := Offers{Fetched: time.Now(), refresh: refresh}
	if policy.ping != nil || len(data.Result) == 0 {
		return o, nil
	}
	if data.Result[0][0] == '{' {
		rows, ids, err := readOffers(data.Result, league)
		if err != nil {
			return Offers{}, err
		}
		for _, id := range ids {
			o.Rows = append(o.Rows, rows[id])
		}
		return o, nil
	}
	if len(data.ID) == 0 || len(data.ID) > 4096 {
		return Offers{}, errOffers
	}
	o.token = data.ID
	seen := map[string]bool{}
	for _, raw := range data.Result {
		var id string
		if json.Unmarshal(raw, &id) != nil || !offerID.MatchString(id) {
			return Offers{}, errOffers
		}
		if !seen[id] {
			o.remaining = append(o.remaining, id)
			seen[id] = true
		}
	}
	o.ids = o.remaining
	return c.fetch(ctx, base, league, o, policy.onOffer, time.Time{})
}

func (c *Client) NextOffers(ctx context.Context, base, league string, o Offers, onRequest func(OfferRequest)) (Offers, error) {
	if !o.More() {
		return o, nil
	}
	if err := ValidateSource(base); err != nil {
		return o, err
	}
	deadline := time.Now().Add(maxQueueWait)
	if err := c.beginOffer(ctx, deadline); err != nil {
		return o, err
	}
	defer c.endOffer()
	return c.fetch(ctx, base, league, o, onRequest, deadline)
}

// offerSlot serializes downloads across pins. The settings window can
// clear the cache while a request is in flight, so never lock across I/O.
func (c *Client) fetch(ctx context.Context, base, league string, o Offers, onRequest func(OfferRequest), deadline time.Time) (Offers, error) {
	ids := o.remaining[:o.PageSize()]
	base = strings.TrimRight(base, "/")
	now := time.Now()
	missing := make([]string, 0, len(ids))
	hits := make(map[string]cachedListing, len(ids))
	c.mu.Lock()
	cacheable := !c.disableFetchCache
	for _, id := range ids {
		entry, ok := c.listings[listingKey{base, league, id}]
		if cacheable && !o.refresh && ok && now.Sub(entry.fetched) < OfferTTL {
			hits[id] = entry
		} else {
			missing = append(missing, id)
		}
	}
	c.mu.Unlock()
	if len(missing) > 0 {
		// First page shares its search's turn. Later pages are paced independently.
		if !deadline.IsZero() {
			if err := c.waitOffer(ctx, RateFetch, deadline); err != nil {
				return o, err
			}
		}
		rows, err := c.fetchRows(ctx, base, league, o.token, missing, onRequest)
		if err != nil {
			return o, err
		}
		now = time.Now()
		c.mu.Lock()
		cacheable = cacheable && !c.disableFetchCache
		if cacheable && c.listings == nil {
			c.listings = make(map[listingKey]cachedListing)
		}
		for _, id := range missing {
			key := listingKey{base, league, id}
			delete(c.listings, key)
			if row, ok := rows[id]; ok {
				entry := cachedListing{row, now}
				if cacheable {
					c.listings[key] = entry
				}
				hits[id] = entry
			}
		}
		for len(c.listings) > maxCachedListings {
			var oldest listingKey
			for key, v := range c.listings {
				if oldest.id == "" || v.fetched.Before(c.listings[oldest].fetched) {
					oldest = key
				}
			}
			delete(c.listings, oldest)
		}
		c.mu.Unlock()
	}
	o.Rows = o.Rows[:len(o.Rows):len(o.Rows)]
	for _, id := range ids {
		if v, ok := hits[id]; ok {
			o.Rows = append(o.Rows, v.row)
			if o.oldest.IsZero() || v.fetched.Before(o.oldest) {
				o.oldest = v.fetched
			}
		}
	}
	o.remaining = o.remaining[len(ids):]
	o.pageLoaded = true
	return o, nil
}

func (c *Client) fetchRows(ctx context.Context, base, league, token string, ids []string, onRequest func(OfferRequest)) (map[string]trade.Listing, error) {
	target := base + "/fetch/" + strings.Join(ids, ",") + "?query=" + url.QueryEscape(token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	var page struct{ Result []json.RawMessage }
	if err := c.do(req, RateFetch, requestPolicy{onOffer: onRequest, count: len(ids), jar: c.sessionJar(league)}, 2<<20, &page); err != nil {
		return nil, err
	}
	if page.Result == nil || len(page.Result) > len(ids) {
		return nil, errOffers
	}
	rows, _, err := readOffers(page.Result, league)
	return rows, err
}

func readOffers(raw []json.RawMessage, league string) (map[string]trade.Listing, []string, error) {
	var ids []string
	byID := make(map[string]trade.Listing, len(raw))
	for _, b := range raw {
		var v struct {
			ID      string
			Gone    bool
			Item    json.RawMessage
			Listing trade.OfferDetails
		}
		if string(b) == "null" {
			continue
		}
		if json.Unmarshal(b, &v) != nil || !offerID.MatchString(v.ID) {
			return nil, nil, errOffers
		}
		if v.Gone {
			continue
		}
		row, ok := v.Listing.OnlineOffer(v.Item, league)
		if !ok {
			continue
		}
		if _, ok := byID[v.ID]; ok {
			continue
		}
		ids = append(ids, v.ID)
		byID[v.ID] = row
	}
	return byID, ids, nil
}
