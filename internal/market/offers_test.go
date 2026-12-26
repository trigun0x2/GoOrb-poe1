package market

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEmptyPageAdvancesSearch(t *testing.T) {
	before := Offers{Fetched: time.Now(), remaining: []string{"gone"}}
	after := before
	after.remaining = nil
	if !after.Advances(before) || before.Advances(after) {
		t.Fatal("missing listing must still advance pagination")
	}
}

func TestConcurrentOfferSlots(t *testing.T) {
	c := New()
	c.nextRequest = time.Now().Add(20 * time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- c.waitOffer(ctx, RateSearch, time.Now().Add(maxQueueWait)) }()
	}
	if first := <-results; first != nil {
		t.Fatal(first)
	}
	if second := <-results; !errors.Is(second, context.DeadlineExceeded) {
		t.Fatal("overlapping refreshes", second)
	}
}

func TestOffersLimits(t *testing.T) {
	for _, base := range []string{"", "https://user:pass@somewhere.invalid", "http://example.org", "https://example.org?q=x", "file:///tmp"} {
		if ValidateSource(base) == nil {
			t.Errorf("accepted %q", base)
		}
	}
	for _, raw := range []string{"{}", `{"result":null}`, `{"id":"a","result":["../secret"]}`, `{"result":["one"]}`, `{"id":"x","result":[123]}`} {
		if _, err := stub(raw, nil).SearchOffers(t.Context(), "https://example.invalid", "Standard", nil, nil); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	for _, tc := range []struct {
		status int
		want   error
	}{{403, ErrDenied}, {401, ErrDenied}, {429, ErrLimited}, {200, ErrLimited}} {
		c := New()
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			h := http.Header{}
			h.Set("Retry-After", "30")
			if tc.status == 200 {
				h.Set("X-Rate-Limit-Rules", "Account,Ip")
				h.Set("X-Rate-Limit-Ip", "3:10:20,6:60:120")
				h.Set("X-Rate-Limit-Ip-State", "2:10:0,6:60:0")
			}
			return &http.Response{StatusCode: tc.status, Header: h, Body: io.NopCloser(strings.NewReader(`{"id":"abc","result":["x"]}`))}, nil
		})
		o, err := c.SearchOffers(t.Context(), "https://example.invalid", "Standard", nil, nil)
		if !errors.Is(err, tc.want) || calls != 1 {
			t.Errorf("HTTP %d: %v, %d calls", tc.status, err, calls)
		}
		if tc.status == 200 && (!o.Pending() || time.Until(c.retry) < 59*time.Second) {
			t.Fatal("did not preserve ids or respect window")
		}
		if tc.status == 429 && time.Until(c.retry) < 29*time.Second {
			t.Fatal("missing backoff")
		}
	}
}

func TestOffersRetryFetch(t *testing.T) {
	const base = "https://www.pathofexile.com/api/trade"
	c := New()
	calls := 0
	c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("search and fetch must remain anonymous")
		}
		calls++
		code, raw := 200, `{"id":"a","result":["x","y"]}`
		if calls > 1 {
			if req.Method != "GET" || req.URL.Path != "/api/trade/fetch/x,y" {
				t.Errorf("repeated search: %s", req.URL)
			}
			if calls == 2 {
				code = 503
			}
			raw = `{"result":[{"id":"x","gone":true},{"id":"y","item":{"league":"Hardcore"},"listing":{"price":{"amount":1,"currency":"divine"},"account":{"name":"Fixture"}}}]}`
		}
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "5:10:30")
		h.Set("X-Rate-Limit-Ip-State", "1:10:0")
		return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})
	o, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil)
	if err == nil || !o.Pending() {
		t.Fatal(o, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = c.NextOffers(ctx, base, "Standard", o, nil); !errors.Is(err, context.Canceled) || calls != 2 {
		t.Fatal(err, calls)
	}
	c.nextRequest = time.Time{}
	o, err = c.NextOffers(t.Context(), base, "Standard", o, nil)
	if err != nil || len(o.Rows) != 0 || o.More() || calls != 3 {
		t.Fatal(o, err, calls)
	}
}

func TestDirectOfferRows(t *testing.T) {
	c := stub(`{"result":[{"id":"x","listing":{"price":{"amount":7,"currency":"exalted"},"account":{"name":"Fixture"}}}]}`, func(req *http.Request) {
		if req.Method != "POST" {
			t.Fatal(req.Method)
		}
	})
	o, err := c.SearchOffers(t.Context(), "https://example.invalid", "Standard", nil, nil)
	if err != nil || len(o.Rows) != 1 || o.Rows[0].Amount != 7 || o.More() {
		t.Fatal(o, err)
	}
}

func TestStatusErrorMessage(t *testing.T) {
	for body, want := range map[string]string{
		`{"error":{"code":2,"message":"Unknown\nleague"}}`:         "Unknown league",
		`<html>Bad gateway</html>`:                                 "",
		`{"error":{"message":"` + strings.Repeat("я", 500) + `"}}`: strings.Repeat("я", 160),
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(body))
		}))
		_, err := New().SearchOffers(context.Background(), s.URL, "My League (PL12345)", []byte("{}"), nil)
		s.Close()
		failed, ok := errors.AsType[*StatusError](err)
		if !ok || failed.Code != http.StatusBadRequest || failed.Message != want {
			t.Fatal(body, err)
		}
	}
}
