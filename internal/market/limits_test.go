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
			_, err := c.SearchOffers(t.Context(), "https://example.invalid", "Standard", nil, nil)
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
