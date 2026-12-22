package market

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func tradeHeaders() http.Header {
	h := http.Header{}
	h.Set("X-Rate-Limit-Rules", "Ip")
	h.Set("X-Rate-Limit-Ip", "15:10:60,600:21600:3600")
	h.Set("X-Rate-Limit-Ip-State", "1:10:0,126:21600:0")
	return h
}

func tradeReply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: tradeHeaders(), Body: io.NopCloser(strings.NewReader(body))}
}

func TestListingCacheByID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		const base = "https://trade.example"
		ids := []string{"a", "b"}
		var pages []string
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			if req.Method == "POST" {
				data, _ := json.Marshal(ids)
				return tradeReply(fmt.Sprintf(`{"id":"q","result":%s}`, data)), nil
			}
			page := strings.TrimPrefix(req.URL.Path, "/fetch/")
			pages = append(pages, page)
			var rows []string
			for _, id := range strings.Split(page, ",") {
				rows = append([]string{fmt.Sprintf(`{"id":%q,"listing":{"account":{"name":%q},"price":{"amount":%d,"currency":"exalted"}}}`, id, id, len(pages))}, rows...)
			}
			return tradeReply(`{"result":[` + strings.Join(rows, ",") + `]}`), nil
		})
		search := func(source, league string, refresh bool, want string) Offers {
			t.Helper()
			n := len(pages)
			count := 0
			fn := c.SearchOffers
			if refresh {
				fn = c.RefreshOffers
			}
			var requests []OfferRequest
			o, err := fn(t.Context(), source, league, nil, func(r OfferRequest) {
				requests = append(requests, r)
				count = r.Count
			})
			if len(requests) != 1+len(pages)-n || requests[0].Endpoint != RateSearch || len(requests) == 2 && requests[1].Endpoint != RateFetch {
				t.Fatal("progress must match actual requests", requests)
			}
			if err != nil || len(o.Rows) != len(ids) {
				t.Fatal(err, o)
			}
			for i, id := range ids {
				if o.Rows[i].Seller != id {
					t.Fatal("order", o.Rows)
				}
			}
			if want == "" {
				if len(pages) != n || count != 0 {
					t.Fatal("unexpected fetch", pages, count)
				}
			} else if len(pages) != n+1 || pages[n] != want || count != len(strings.Split(want, ",")) {
				t.Fatal(want, pages, count)
			}
			return o
		}
		search(base, "Standard", false, "a,b")
		time.Sleep(4 * time.Minute)
		ids = []string{"b", "c", "a"}
		mixed := search(base, "Standard", false, "c")
		if !mixed.Fresh() || mixed.Rows[0].Amount != 1 || mixed.Rows[1].Amount != 2 {
			t.Fatal(mixed)
		}
		search(base, "Standard", false, "")
		time.Sleep(time.Minute)
		if mixed.Fresh() {
			t.Fatal("cache hit extended old listing lifetime")
		}
		search(base, "Standard", false, "b,a")
		fresh := search(base, "Standard", true, "b,c,a")
		if fresh.Rows[0].Amount != 4 {
			t.Fatal(fresh)
		}
		search(base, "Hardcore", false, "b,c,a")
		search("https://other.example", "Standard", false, "b,c,a")
		c.DisableFetchCache(true)
		idsOnly := fresh.SearchOnly()
		if !idsOnly.Pending() || len(idsOnly.Rows) != 0 {
			t.Fatal("expected only query and IDs")
		}
		for range 2 {
			n := len(pages)
			o, err := c.NextOffers(t.Context(), base, "Standard", idsOnly, nil)
			if err != nil || len(o.Rows) != 3 || len(pages) != n+1 || pages[n] != "b,c,a" || len(c.listings) != 0 {
				t.Fatal(err, pages, o)
			}
		}
		c.DisableFetchCache(false)
		search(base, "Standard", false, "b,c,a")
		search(base, "Standard", false, "")
	})
}

func TestUnknownLimitsAndQueueBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		start := time.Now()
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			resp := tradeReply(`{"result":[]}`)
			if calls == 1 {
				resp.Header = nil
			}
			return resp, nil
		})
		search := func(want error) {
			t.Helper()
			_, err := c.SearchOffers(t.Context(), "https://trade.example", "Standard", nil, nil)
			if err != want {
				t.Fatal(err, want)
			}
		}
		search(nil)
		if g := c.SearchLimit(); !g.Startup || time.Until(g.Until) != 5*time.Second {
			t.Fatal(g)
		}
		time.Sleep(4 * time.Second)
		search(ErrLimited)
		if calls != 1 {
			t.Fatal(calls)
		}
		time.Sleep(time.Second)
		search(nil)
		if c.SearchLimit() != (SearchLimit{}) {
			t.Fatal("server rules did not replace startup cap")
		}
		c.nextRequest = time.Now().Add(maxQueueWait)
		search(ErrQueueBusy)
		if time.Since(start) != 5*time.Second {
			t.Fatal("known long wait must reject immediately")
		}
		c.offerSlot <- struct{}{}
		search(ErrQueueBusy)
		c.endOffer()
		if time.Since(start) != 5*time.Second+maxQueueWait || calls != 2 {
			t.Fatal("queued request leaked", calls)
		}
	})
}

func TestLimitHistoryRestoresUnexplained429(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		const base = "https://trade.example/private"
		var buf bytes.Buffer
		prev := slog.Default()
		defer slog.SetDefault(prev)
		slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
		open := func() *Client {
			c := New()
			c.EnableLimitHistory(dir, base)
			return c
		}
		c := open()
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return tradeReply(`{"result":[]}`), nil
			}
			h := http.Header{"Retry-After": {"600"}, "Set-Cookie": {"private"}, "Content-Type": {"text/html; charset=UTF-8"}}
			return &http.Response{StatusCode: 429, Header: h, Body: http.NoBody}, nil
		})
		if _, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != nil {
			t.Fatal(err)
		}
		time.Sleep(6 * time.Second)
		if _, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != ErrLimited {
			t.Fatal(err)
		}
		for _, part := range []string{`"rate_headers":false`, `"response_type":"html"`, `"retry_after_s":600`, `"local_estimate":[`} {
			if !strings.Contains(buf.String(), part) {
				t.Fatal(buf.String())
			}
		}
		raw, err := os.ReadFile(c.historyPath)
		if err != nil || strings.Contains(string(raw)+buf.String(), "private") {
			t.Fatal("missing or unsafe diagnostics", err)
		}
		time.Sleep(20 * time.Second)
		restored := open()
		if g := restored.SearchLimit(); !g.Server || time.Until(g.Until) != 580*time.Second {
			t.Fatal(g, buf.String())
		}
		if w := restored.Limits(RateSearch).Windows; len(w) != 2 || w[0].Used != 0 || w[1].Used != 127 {
			t.Fatal(w)
		}
		restored.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("blocked refresh sent"); return nil, nil })
		if _, err := restored.RefreshOffers(t.Context(), base, "Standard", nil, nil); err != ErrLimited {
			t.Fatal(err)
		}
		other := New()
		other.EnableLimitHistory(dir, "https://other.example")
		if other.SearchLimit() != (SearchLimit{}) {
			t.Fatal("source isolation")
		}
		time.Sleep(580 * time.Second)
		if open().SearchLimit() != (SearchLimit{}) {
			t.Fatal("server pause never expired")
		}
		if err := os.WriteFile(c.historyPath, []byte(`{"Version":1,"States":[{"Budgets":[{"Used":1}]}]}`), 0600); err != nil {
			t.Fatal(err)
		}
		if len(open().Limits(RateSearch).Windows) != 0 {
			t.Fatal("accepted corrupt history")
		}
	})
}

func TestHistoryRestoresSearchAndFetchWindows(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		c := New()
		c.EnableLimitHistory(dir, "trade")
		r := &http.Response{StatusCode: http.StatusOK, Header: tradeHeaders()}
		r.Header.Set("X-Rate-Limit-Ip-State", "14:10:0,127:21600:0")
		c.recordLimits(RateSearch, r, time.Now())
		c.recordLimits(RateFetch, &http.Response{StatusCode: http.StatusOK, Header: tradeHeaders()}, time.Now())
		c.saveLimitHistory()
		time.Sleep(16 * time.Second)
		next := New()
		next.EnableLimitHistory(dir, "trade")
		if g := next.SearchLimit(); !g.Safety || time.Until(g.Until) != 14*time.Second {
			t.Fatal(g)
		}
		if w := next.Limits(RateFetch).Windows; len(w) != 2 || w[0].Used != 0 || w[1].Used != 126 {
			t.Fatal(w)
		}
	})
}
