package market

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func stub(body string, check func(*http.Request)) *Client {
	c := New()
	c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if check != nil {
			check(req)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return c
}

func TestCurrent(t *testing.T) {
	c := stub(`[{"Value":"HC Next","IsCurrent":true},{"Value":"Past"},{"Value":"Standard","IsCurrent":true},{"Value":"Next","IsCurrent":true},{"Value":"Next","IsCurrent":true}]`, func(r *http.Request) {
		if r.URL.String() != endpoint || r.Method != "GET" || !strings.Contains(r.UserAgent(), "GoOrb") {
			t.Fatal(r)
		}
	})
	names, err := c.Current(t.Context())
	if err != nil || !slices.Equal(names, []string{"Next", "HC Next"}) {
		t.Fatal(names, err)
	}
	for _, body := range []string{`[]`, `[{"Value":"a/b","IsCurrent":true}]`, `[{"Value":"a\tb","IsCurrent":true}]`, `{}`, strings.Repeat(" ", 1<<20+1)} {
		if _, err := stub(body, nil).Current(t.Context()); err == nil {
			t.Fatal("bad response accepted")
		}
	}
}

func TestPrice(t *testing.T) {
	it, err := item.Parse("Item Class: Amulets\nRarity: Unique\nAstramentis\nStellar Amulet\n--------\n+72 to all Attributes")
	if err != nil {
		t.Fatal(err)
	}
	q := Lookup("HC Next", it)
	c := stub(`{"Items":[{"Name":"Other","Type":"Stellar Amulet","CurrentPrice":8},{"Name":"Astramentis","Type":"Stellar Amulet","CurrentPrice":42.5,"PriceLogs":[null,{"Price":12,"Time":"2026-12-18T00:00:00.0000000Z"},{"Price":14,"Time":"2026-12-17T00:00:00Z"},{"Price":16,"Time":"2026-12-16T00:00:00Z"}]}]}`, func(r *http.Request) {
		if r.URL.String() != endpoint+"/HC%20Next/Uniques/ByCategory?category=accessory&referenceCurrency=exalted&search=Astramentis" || r.Body != nil || len(r.Cookies()) != 0 {
			t.Fatal(r)
		}
	})
	price, err := c.Price(t.Context(), q)
	if err != nil || price.Price != 42.5 || len(price.History) != 3 || price.History[0].Price != 12 || price.Fetched.IsZero() {
		t.Fatal(price, err)
	}
	if _, err := c.Price(t.Context(), q); !errors.Is(err, ErrLimited) {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"Items":[{"Name":"Astramentis","Type":"Other","CurrentPrice":12}]}`,
		`{"Items":[{"Name":"Astramentis","Type":"Stellar Amulet","CurrentPrice":null}]}`,
		`{"Items":[{"Name":"Astramentis","Type":"Stellar Amulet","CurrentPrice":10},{"Name":"Astramentis","Type":"Stellar Amulet","CurrentPrice":12}]}`,
	} {
		if _, err := stub(body, nil).Price(t.Context(), q); !errors.Is(err, ErrNoPrice) {
			t.Fatal(body, err)
		}
	}
}

func TestCurrencyAndUnsupported(t *testing.T) {
	c := stub(`{"Items":[{"Text":"Divine Orb","CurrentPrice":311.55}]}`, func(r *http.Request) {
		if r.URL.String() != endpoint+"/Standard/Currencies/ByCategory?category=currency&referenceCurrency=exalted&search=Divine+Orb" {
			t.Fatal(r)
		}
	})
	it, err := item.Parse("Item Class: Stackable Currency\nRarity: Currency\nDivine Orb")
	if err != nil {
		t.Fatal(err)
	}
	quote, err := c.Price(t.Context(), Lookup("Standard", it))
	if err != nil || quote.Price != 311.55 {
		t.Fatal(quote, err)
	}
	for _, it := range []item.Item{{Rarity: "Rare", Name: "Ember Loop", Base: "Ruby Ring"}, {Rarity: "Magic", Base: "Gold Ring"}, {Rarity: "Currency", Base: "Uncut Skill Gem", GemLevel: 5}, {Rarity: "Unique", Base: "Gold Ring"}} {
		if q := Lookup("Standard", it); q != (Query{}) {
			t.Fatal(q)
		}
	}
}

func TestDailyPriceHistory(t *testing.T) {
	today := time.Now().UTC().Format("2006-01-02")
	c := stub(`{"Items":[{"Name":"Heart of the Well","Type":"Diamond","CurrentPrice":150,"CurrentQuantity":"13128",
	"PriceLogs":[{"Price":150,"Time":"`+today+`T00:00:00Z","Quantity":13128},null,{"Price":239.47,"Time":"2026-12-16T00:00:00Z","Quantity":7607}]}]}`, nil)
	q := Lookup("Standard", item.Item{Class: "Jewels", Rarity: "Unique", Name: "Heart of the Well", Base: "Diamond"})
	quote, err := c.Price(t.Context(), q)
	if err != nil || q.Category != "jewel" || quote.Quantity != 13128 || len(quote.History) != 1 || quote.History[0].Quantity != 7607 {
		t.Fatal(quote, err)
	}
}

func TestBackoffAndCancel(t *testing.T) {
	c := New()
	calls := 0
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"120"}}, Body: http.NoBody}, nil
	})
	_, err := c.Current(t.Context())
	if !errors.Is(err, ErrLimited) || time.Until(c.retry) < 119*time.Second {
		t.Fatal(err, c.retry)
	}
	_, err = c.Price(t.Context(), Query{League: "Hardcore", Category: "currency", Base: "Divine Orb"})
	if !errors.Is(err, ErrLimited) || calls != 1 {
		t.Fatal(err, calls)
	}
	if delay := retryDelay(time.Now().Add(time.Minute).UTC().Format(http.TimeFormat)); delay < 58*time.Second || delay > time.Minute {
		t.Fatal(delay)
	}
	c = New()
	ctx, cancel := context.WithCancel(t.Context())
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		cancel()
		return nil, r.Context().Err()
	})
	if _, err = c.Current(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestLiveScout(t *testing.T) {
	if os.Getenv("GOORB_MARKET_TEST") != "1" {
		t.Skip("requires PoE2Scout network access")
	}
	c := New()
	names, err := c.Current(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Log(names)
	q := Lookup(names[0], item.Item{Rarity: "Unique", Class: "Amulets", Name: "Astramentis", Base: "Stellar Amulet"})
	quote, err := c.Price(t.Context(), q)
	if err != nil || quote.Price <= 0 {
		t.Fatal(err, quote)
	}
	t.Log(q, quote)
}
