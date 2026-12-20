package market

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestRateSnapshotsFromSearchAndFetch(t *testing.T) {
	c := New()
	requests := 0
	c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		requests++
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Account, Ip")
		h.Set("X-Rate-Limit-Ip", "5:10:30, 15:60:120")
		h.Set("X-Rate-Limit-Ip-State", "4:10:0,3:60:0")
		body := `{"id":"abc","result":["one"]}`
		if req.Method == http.MethodGet {
			h.Set("X-Rate-Limit-Account", "12:5:30")
			h.Set("X-Rate-Limit-Account-State", "11:5:0")
			h.Set("X-Rate-Limit-Ip-State", "2:10:0,7:60:0")
			body = `{"result":[]}`
		}
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if _, err := c.SearchOffers(t.Context(), "https://example.invalid", "Standard", nil, nil); err != nil {
		t.Fatal(err)
	}
	s, f := c.Limits(RateSearch), c.Limits(RateFetch)
	if len(s.Windows) != 2 || len(f.Windows) != 3 || s.Windows[0] != (RateWindow{"IP", 4, 5, 12 * time.Second}) || f.Windows[0] != (RateWindow{"ACCOUNT", 11, 12, 7 * time.Second}) || f.Windows[2].Used != 7 || !s.RetryUntil.IsZero() {
		t.Fatal(s, f)
	}
	s.Windows[0].Used = 5
	if c.Limits(RateSearch).Windows[0].Used != 4 || requests != 2 {
		t.Fatal("snapshot mutated the client or fetched extra data")
	}
}

func TestLimitPenaltiesAndInvalidHeaders(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		code         int
		state, retry string
		delay        time.Duration
		windows      int
	}{
		{200, "3:10:0", "", 12 * time.Second, 1},
		{200, "1:10:30", "", 30 * time.Second, 1},
		{429, "1:10:30", "45", 45 * time.Second, 1},
		{429, "", "12", 12 * time.Second, 0},
		{503, "broken", "17", 17 * time.Second, 0},
		{200, "1:60:0", "", 0, 0},
		{200, "bad:10:0", "", 0, 0},
		{200, "1:10:0,1:60:14", "", 14 * time.Second, 1},
	} {
		c := New()
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "3:10:50")
		h.Set("X-Rate-Limit-Ip-State", tc.state)
		h.Set("Retry-After", tc.retry)
		c.recordLimits(RateExchange, &http.Response{StatusCode: tc.code, Header: h}, now)
		s := c.Limits(RateExchange)
		if s.Observed != now || len(s.Windows) != tc.windows || s.RetryUntil != c.retry || max(0, c.retry.Sub(now)) != tc.delay {
			t.Errorf("%+v got %+v", tc, s)
		}
	}
}

func TestRollingLimitExtra(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			h := http.Header{}
			h.Set("X-Rate-Limit-Rules", "Ip")
			h.Set("X-Rate-Limit-Ip", "2:10:30,5:60:120")
			// A stale count must not release a slot reserved at send time.
			h.Set("X-Rate-Limit-Ip-State", "1:10:0,1:60:0")
			return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(`{"result":[]}`))}, nil
		})
		search := func(want error) {
			t.Helper()
			_, err := c.SearchOffersNow(t.Context(), "https://example.invalid", "Standard", nil, nil)
			if err != want {
				t.Fatalf("search error %v, want %v", err, want)
			}
		}
		start := time.Now()
		search(nil)
		time.Sleep(4 * time.Second)
		search(nil)
		if !c.retry.Equal(start.Add(12*time.Second)) || time.Since(start) != 4*time.Second {
			t.Fatal("buffer must apply to the oldest slot only when full", c.retry)
		}
		c.SetLimitExtra(MaxLimitExtra)
		if !c.retry.Equal(start.Add(20 * time.Second)) {
			t.Fatal(c.retry)
		}
		c.SetLimitExtra(MinLimitExtra)
		time.Sleep(6 * time.Second)
		search(ErrLimited)
		time.Sleep(500 * time.Millisecond)
		s := c.Limits(RateSearch)
		if s.Windows[0].Used != 1 || s.Windows[1].Used != 2 || !s.RetryUntil.IsZero() || calls != 2 {
			t.Fatal(s, calls)
		}
		search(nil)
		if calls != 3 || time.Until(c.retry) != 4*time.Second {
			t.Fatal("second slot did not keep its original timestamp", calls, c.retry)
		}
	})
}

func TestLimitExtraRespectsServerPause(t *testing.T) {
	c := New()
	now := time.Now()
	h := http.Header{}
	h.Set("X-Rate-Limit-Rules", "Ip")
	h.Set("X-Rate-Limit-Ip", "2:10:30")
	h.Set("X-Rate-Limit-Ip-State", "2:10:0")
	h.Set("Retry-After", "45")
	c.recordLimits(RateExchange, &http.Response{StatusCode: 429, Header: h}, now)
	c.SetLimitExtra(MinLimitExtra)
	if s := c.Limits(RateExchange); s.RetryUntil.Sub(now) != 45*time.Second || s.Windows[0].Period != 10500*time.Millisecond {
		t.Fatal(s)
	}
	c.recordLimits(scout, &http.Response{StatusCode: 200, Header: h}, now)
	if s := c.Limits(scout); s.RetryUntil.Sub(now) != 10*time.Second {
		t.Fatal(s)
	}
}

func TestLastSearchExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		if got := c.SearchLimit(); got != (SearchLimit{}) {
			t.Fatal(got)
		}
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip,Account")
		h.Set("X-Rate-Limit-Ip", "5:10:30,15:60:120")
		h.Set("X-Rate-Limit-Ip-State", "4:10:0,13:60:0")
		h.Set("X-Rate-Limit-Account", "3:15:60")
		h.Set("X-Rate-Limit-Account-State", "2:15:0")
		c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		if g := c.SearchLimit(); !g.Last || time.Until(g.Until) != 17*time.Second {
			t.Fatal(g)
		}
		c.SetLimitExtra(500 * time.Millisecond)
		time.Sleep(11 * time.Second)
		if g := c.SearchLimit(); !g.Last || time.Until(g.Until) != 4500*time.Millisecond {
			t.Fatal(g)
		}
		time.Sleep(4500 * time.Millisecond)
		if g := c.SearchLimit(); g != (SearchLimit{}) {
			t.Fatal(g)
		}
	})
}

func TestConcurrentWindowsShareLastSearch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "5:10:30")
		h.Set("X-Rate-Limit-Ip-State", "3:10:0")
		c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		sent := make(chan struct{}, 2)
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			sent <- struct{}{}
			time.Sleep(2 * time.Second)
			return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(`{"result":[]}`))}, nil
		})
		done := make(chan error, 2)
		for range 2 {
			go func() {
				_, err := c.SearchOffers(t.Context(), "https://example.invalid", "Standard", nil, nil)
				done <- err
			}()
		}
		first, second := <-done, <-done
		if len(sent) != 1 || first != ErrLastSearch || second != nil || !c.SearchLimit().Last {
			t.Fatal("two windows spent the final slot", len(sent), first, second)
		}
	})
}

func TestReservedSearchAndManualFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		const base = "https://example.invalid"
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			h := http.Header{}
			h.Set("X-Rate-Limit-Rules", "Ip")
			h.Set("X-Rate-Limit-Ip", "5:10:30")
			h.Set("X-Rate-Limit-Ip-State", "4:10:0")
			data := `{"result":[]}`
			switch calls {
			case 1:
			case 2:
				h.Set("X-Rate-Limit-Ip-State", "5:10:0")
				data = `{"id":"q","result":["one"]}`
			case 3:
				if req.Method != "GET" {
					t.Fatal(req.Method)
				}
				h.Set("X-Rate-Limit-Ip-State", "1:10:0")
				data = `{"result":[{"id":"one","listing":{"account":{"name":"Item"},"price":{"amount":1,"currency":"divine"}}}]}`
			default:
				t.Fatal("unexpected request", calls)
			}
			return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(data))}, nil
		})
		if _, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != ErrLastSearch || calls != 1 {
			t.Fatal(err, calls)
		}
		o, err := c.SearchOffersNow(t.Context(), base, "Standard", nil, nil)
		if err != nil || len(o.Rows) != 1 || calls != 3 {
			t.Fatal(err, o, calls)
		}
		if g := c.SearchLimit(); g.Last || g.Until.IsZero() {
			t.Fatal(g)
		}
		if _, err = c.SearchOffersNow(t.Context(), base, "Standard", nil, nil); err != ErrLimited || calls != 3 {
			t.Fatal(err, calls)
		}
		time.Sleep(12 * time.Second)
		if g := c.SearchLimit(); g != (SearchLimit{}) {
			t.Fatal(g)
		}
	})
}

func TestManualSearchHonorsServerCooldown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		calls := 0
		c.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
			calls++
			h := http.Header{}
			h.Set("X-Rate-Limit-Rules", "Ip")
			h.Set("X-Rate-Limit-Ip", "5:10:30")
			h.Set("X-Rate-Limit-Ip-State", "4:10:30")
			return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(`{"id":"q","result":["one"]}`))}, nil
		})
		const base = "https://example.invalid"
		o, err := c.SearchOffersNow(t.Context(), base, "Standard", nil, nil)
		if err != ErrLimited || !o.Pending() || calls != 1 {
			t.Fatal(o, err, calls)
		}
		h := http.Header{"Retry-After": {"45"}}
		c.recordLimits(RateFetch, &http.Response{StatusCode: 429, Header: h}, time.Now())
		if g := c.SearchLimit(); g.Last || time.Until(g.Until) != 45*time.Second {
			t.Fatal(g)
		}
		time.Sleep(30 * time.Second)
		if _, err = c.SearchOffersNow(t.Context(), base, "Standard", nil, nil); err != ErrLimited || calls != 1 {
			t.Fatal(err, calls)
		}
		if _, err = c.NextOffers(t.Context(), base, "Standard", o); err != ErrLimited || calls != 1 {
			t.Fatal(err, calls)
		}
		time.Sleep(15 * time.Second)
		if g := c.SearchLimit(); g != (SearchLimit{}) {
			t.Fatal(g)
		}
	})
}
