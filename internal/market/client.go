// Package market retrieves poe.ninja estimates and optional seller listings.
// Its quotes are aggregates, never individual offers.
package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/trade"
	"github.com/ward-sentry/GoOrb/internal/version"
)

const leaguesURL = "https://www.pathofexile.com/api/leagues?type=main&realm=pc"

var ErrLimited = errors.New("market rate limit")
var ErrDenied = errors.New("market access denied")
var ErrNoPrice = errors.New("no matching market price")

// StatusError keeps the explanation the trade site sends with a failed request.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("market HTTP %d", e.Code)
	}
	return fmt.Sprintf("market HTTP %d: %s", e.Code, e.Message)
}

func readStatusError(resp *http.Response) error {
	e := &StatusError{Code: resp.StatusCode}
	var body struct{ Error struct{ Message string } }
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	if err != nil || json.Unmarshal(data, &body) != nil {
		return e
	}
	text := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, body.Error.Message))
	e.Message = strings.TrimSpace(string(text[:min(len(text), 160)]))
	return e
}

type Client struct {
	http                            http.Client
	offerSlot                       chan struct{}
	listings                        map[listingKey]cachedListing
	disableFetchCache               bool
	historyPath                     string
	estimates                       ninjaCache
	mu                              sync.Mutex
	nextRequest, retry, searchPause time.Time
	limits                          [rateEndpoints]rateState
	limitExtra                      time.Duration
	guardDisabled                   bool
	session                         *sessionCookies
	privateLeagues                  []string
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

type requestPolicy struct {
	throttle bool
	onOffer  func(OfferRequest)
	ping     *RequestTiming
	count    int
	jar      http.CookieJar // nil uses the anonymous jar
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
		if policy.jar != nil {
			client.Jar = policy.jar
		}
		defer client.CloseIdleConnections()
		resp, err = policy.ping.send(&client, req)
	} else {
		client := c.http
		if policy.jar != nil {
			client.Jar = policy.jar
		}
		resp, err = client.Do(req)
	}
	if err != nil {
		if endpoint != ninja {
			c.saveLimitHistory()
		}
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	localStart := time.Now()
	c.recordLimits(endpoint, resp, localStart)
	if endpoint != ninja {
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
		return readStatusError(resp)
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

// Current lists the public seasonal leagues of the PC realm.
func (c *Client) Current(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, leaguesURL, nil)
	if err != nil {
		return nil, err
	}
	var entries []struct {
		ID    string
		Event bool
		Rules []struct{ ID string }
	}
	if err := c.do(req, ninja, requestPolicy{}, 1<<20, &entries); err != nil {
		return nil, err
	}
	var names, hardcore []string
next:
	for _, e := range entries {
		if e.ID == "Standard" || e.ID == "Hardcore" {
			continue
		}
		group := &names
		for _, rule := range e.Rules {
			switch rule.ID {
			case "NoParties": // Solo self-found leagues have no trade.
				continue next
			case "HardMode": // The permanent Ruthless leagues.
				if !e.Event {
					continue next
				}
			case "Hardcore":
				group = &hardcore
			}
		}
		if err := trade.ValidateLeague(e.ID); err != nil {
			return nil, err
		}
		if !slices.Contains(*group, e.ID) {
			*group = append(*group, e.ID)
		}
	}
	names = append(names, hardcore...)
	if len(names) > 16 {
		return nil, errors.New("unexpected league list")
	}
	if len(names) == 0 { // Between two seasons.
		names = []string{"Standard", "Hardcore"}
	}
	return names, nil
}
