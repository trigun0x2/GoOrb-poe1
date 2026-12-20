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

const OfferTTL = time.Minute

// Offers holds a price-ordered search and the pages already loaded.
// Only the UI thread owns cached copies. Workers return a new slice on append.
type Offers struct {
	Rows       []trade.Listing
	Fetched    time.Time
	token      string
	remaining  []string
	pageLoaded bool
}

func (o Offers) More() bool    { return len(o.remaining) > 0 }
func (o Offers) Pending() bool { return o.More() && !o.pageLoaded }
func (o Offers) PageSize() int { return min(10, len(o.remaining)) }

// All price windows share a client. Reserve the next search/page under the
// same lock as the check so concurrent refreshes never take the same slot.
func (c *Client) waitOffer(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		now := time.Now()
		if now.Before(c.retry) {
			c.mu.Unlock()
			return ErrLimited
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
	if u.Scheme != "https" && !(u.Scheme == "http" && (host == "localhost" || net.ParseIP(host).IsLoopback())) {
		return errors.New("listingsURL requires HTTPS or local HTTP")
	}
	return nil
}

var offerID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")
var errOffers = errors.New("invalid listing response")

// SearchOffers accepts priced rows directly or ordered IDs for a follow-up fetch.
func (c *Client) SearchOffers(ctx context.Context, base, league string, payload []byte, onFetch func(int)) (Offers, error) {
	return c.searchOffers(ctx, base, league, payload, onFetch, autoSearch)
}

// SearchOffersNow is reserved for explicit clicks. Server cooldowns still apply.
func (c *Client) SearchOffersNow(ctx context.Context, base, league string, payload []byte, onFetch func(int)) (Offers, error) {
	return c.searchOffers(ctx, base, league, payload, onFetch, normalRequest)
}

func (c *Client) searchOffers(ctx context.Context, base, league string, payload []byte, onFetch func(int), policy requestPolicy) (Offers, error) {
	if err := ValidateSource(base); err != nil {
		return Offers{}, err
	}
	if err := trade.ValidateLeague(league); err != nil {
		return Offers{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/search/poe2/"+url.PathEscape(league), bytes.NewReader(payload))
	if err != nil {
		return Offers{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	var data struct {
		ID     string
		Result []json.RawMessage
	}
	if err := c.waitOffer(ctx); err != nil {
		return Offers{}, err
	}
	if err := c.do(req, RateSearch, policy, 2<<20, &data); err != nil {
		return Offers{}, err
	}
	if data.Result == nil || len(data.Result) > 100 {
		return Offers{}, errOffers
	}
	o := Offers{Fetched: time.Now()}
	if len(data.Result) == 0 {
		return o, nil
	}
	if data.Result[0][0] == '{' {
		rows, err := readOffers(data.Result, league, nil)
		if err != nil {
			return Offers{}, err
		}
		o.Rows = rows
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
	if onFetch != nil {
		onFetch(o.PageSize())
	}
	pagePolicy := normalRequest
	if policy == normalRequest {
		pagePolicy = manualFirstPage
	}
	return c.fetch(ctx, base, league, o, pagePolicy)
}

func (c *Client) NextOffers(ctx context.Context, base, league string, o Offers) (Offers, error) {
	if !o.More() {
		return o, nil
	}
	if err := ValidateSource(base); err != nil {
		return o, err
	}
	if err := c.waitOffer(ctx); err != nil {
		return o, err
	}
	return c.fetch(ctx, base, league, o, normalRequest)
}

func (c *Client) fetch(ctx context.Context, base, league string, o Offers, policy requestPolicy) (Offers, error) {
	ids := o.remaining[:o.PageSize()]
	target := strings.TrimRight(base, "/") + "/fetch/" + strings.Join(ids, ",") + "?realm=poe2&query=" + url.QueryEscape(o.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return o, err
	}
	var page struct{ Result []json.RawMessage }
	if err := c.do(req, RateFetch, policy, 2<<20, &page); err != nil {
		return o, err
	}
	if page.Result == nil || len(page.Result) > len(ids) {
		return o, errOffers
	}
	rows, err := readOffers(page.Result, league, ids)
	if err != nil {
		return o, err
	}
	o.Rows = append(o.Rows[:len(o.Rows):len(o.Rows)], rows...)
	o.remaining = o.remaining[len(ids):]
	o.pageLoaded = true
	return o, nil
}

// Preserve the order of the search even if the details arrive out of order.
func readOffers(raw []json.RawMessage, league string, ids []string) ([]trade.Listing, error) {
	direct := ids == nil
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
			return nil, errOffers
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
		if direct {
			ids = append(ids, v.ID)
		}
		byID[v.ID] = row
	}
	var rows []trade.Listing
	for _, id := range ids {
		if row, ok := byID[id]; ok {
			rows = append(rows, row)
		}
	}
	return rows, nil
}
