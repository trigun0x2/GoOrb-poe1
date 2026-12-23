package market

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestRateLimitGuardToggle(t *testing.T) {
	c := New()
	h := http.Header{}
	h.Set("X-Rate-Limit-Rules", "Ip")
	h.Set("X-Rate-Limit-Ip", "3:60:600")
	h.Set("X-Rate-Limit-Ip-State", "2:60:0")
	c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
	if !c.SearchLimit().Safety {
		t.Fatal("guard must default to on")
	}
	h.Set("X-Rate-Limit-Ip-State", "3:60:0")
	c.recordLimits(RateFetch, &http.Response{StatusCode: 200, Header: h}, time.Now())
	c.SetRateLimitGuard(false)
	if g := c.SearchLimit(); g != (SearchLimit{}) {
		t.Fatal(g)
	}
	calls := 0
	c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		body := `{"id":"abc","result":["one"]}`
		if req.Method == http.MethodGet {
			body = `{"result":[]}`
		}
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if _, err := c.SearchOffers(t.Context(), "https://example.invalid", "Standard", nil, nil); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	for _, ep := range []RateEndpoint{RateSearch, RateFetch} {
		s := c.Limits(ep)
		if len(s.Windows) != 1 || s.Windows[0].Used != 3 || !s.RetryUntil.IsZero() {
			t.Fatal(s)
		}
	}
	c.SetRateLimitGuard(true)
	if c.SearchLimit().Until.IsZero() {
		t.Fatal("lost counters while guard was off")
	}
}

func TestRateLimitGuardKeepsServerCooldown(t *testing.T) {
	for _, ep := range []RateEndpoint{RateSearch, RateFetch, RateExchange} {
		c := New()
		c.SetRateLimitGuard(false)
		now := time.Now()
		c.recordLimits(ep, &http.Response{StatusCode: 200}, now)
		if !c.requestLimit(ep).Until.IsZero() {
			t.Fatal("startup pause", ep)
		}
		h := http.Header{}
		h.Set("Retry-After", "45")
		c.recordLimits(ep, &http.Response{StatusCode: 429, Header: h}, now)
		g := c.requestLimit(ep)
		if !g.Server || g.Until.Sub(now) != 45*time.Second {
			t.Fatal(ep, g)
		}
		h.Del("Retry-After")
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "3:60:600")
		h.Set("X-Rate-Limit-Ip-State", "3:60:120")
		c.recordLimits(ep, &http.Response{StatusCode: 200, Header: h}, now)
		if g = c.requestLimit(ep); !g.Server || g.Until.Sub(now) != 120*time.Second {
			t.Fatal(ep, g)
		}
	}
}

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
		{429, "", "", time.Minute, 0},
		{429, "", "invalid", time.Minute, 0},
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
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "3:10:30,5:60:120")
		h.Set("X-Rate-Limit-Ip-State", "1:10:0,1:60:0")
		start := time.Now()
		c.recordLimits(RateFetch, &http.Response{StatusCode: 200, Header: h}, start)
		time.Sleep(4 * time.Second)
		c.reserveLimits(RateFetch, time.Now())
		// A stale count must not release a slot reserved at send time.
		c.recordLimits(RateFetch, &http.Response{StatusCode: 200, Header: h}, start.Add(-time.Second))
		if g := c.SearchLimit(); !g.Safety || !g.Until.Equal(start.Add(12*time.Second)) {
			t.Fatal("fetch reserve must hold back new searches", g)
		}
		c.SetLimitExtra(MaxLimitExtra)
		if !c.SearchLimit().Until.Equal(start.Add(20 * time.Second)) {
			t.Fatal(c.SearchLimit())
		}
		c.SetLimitExtra(MinLimitExtra)
		time.Sleep(6500 * time.Millisecond)
		s := c.Limits(RateFetch)
		if s.Windows[0].Used != 1 || s.Windows[1].Used != 2 || c.SearchLimit() != (SearchLimit{}) {
			t.Fatal(s)
		}
		c.reserveLimits(RateFetch, time.Now())
		if time.Until(c.SearchLimit().Until) != 4*time.Second {
			t.Fatal("second slot did not keep its original timestamp")
		}
	})
}

func TestSearchServerCorrectsRestoredSixHourWindow(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		open := func() *Client {
			c := New()
			c.EnableLimitHistory(dir, "trade")
			return c
		}
		c := open()
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "600:21600:3600")
		record := func(state string) {
			h.Set("X-Rate-Limit-Ip-State", state)
			c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		}
		check := func(want uint32) {
			t.Helper()
			if w := c.Limits(RateSearch).Windows; len(w) != 1 || w[0].Used != want {
				t.Fatalf("want %d used, got %v", want, w)
			}
		}
		record("567:21600:0")
		c.saveLimitHistory()
		time.Sleep(32 * time.Second)
		c = open()
		check(567)
		c.reserveLimits(RateSearch, time.Now())
		check(568)
		record("488:21600:0")
		check(488)
		c.saveLimitHistory()
		c = open()
		check(488)
		time.Sleep(6*time.Hour + DefaultLimitExtra - 32*time.Second)
		check(1)
		record("554:21600:0")
		time.Sleep(time.Second)
		c.reserveLimits(RateSearch, time.Now())
		record("1:21600:0")
		check(1)
		time.Sleep(6*time.Hour + DefaultLimitExtra - time.Second)
		check(1)
		time.Sleep(time.Second)
		check(0)
	})
}

func TestFetchCorrectionKeepsServerPenalty(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "1000:21600:1800")
		h.Set("X-Rate-Limit-Ip-State", "999:21600:0")
		h.Set("Retry-After", "60")
		c.recordLimits(RateFetch, &http.Response{StatusCode: 429, Header: h}, time.Now())
		time.Sleep(time.Second)
		h.Del("Retry-After")
		h.Set("X-Rate-Limit-Ip-State", "0:21600:0")
		c.recordLimits(RateFetch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		if g := c.SearchLimit(); !g.Server || time.Until(g.Until) != 59*time.Second {
			t.Fatal(g)
		}
		time.Sleep(59 * time.Second)
		if g := c.SearchLimit(); g != (SearchLimit{}) {
			t.Fatal(g)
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
		h.Set("X-Rate-Limit-Account", "3:45:60")
		h.Set("X-Rate-Limit-Account-State", "2:45:0")
		c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		if g := c.SearchLimit(); !g.Safety || time.Until(g.Until) != 47*time.Second {
			t.Fatal(g)
		}
		c.SetLimitExtra(500 * time.Millisecond)
		time.Sleep(11 * time.Second)
		if g := c.SearchLimit(); !g.Safety || time.Until(g.Until) != 34500*time.Millisecond {
			t.Fatal(g)
		}
		time.Sleep(34500 * time.Millisecond)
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
		// No known limits until the first slow response reaches the client.
		h.Set("X-Rate-Limit-Ip-State", "4:10:0")
		sent := make(chan struct{}, 2)
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			sent <- struct{}{}
			time.Sleep(1200 * time.Millisecond)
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
		oneLimited := first == ErrLimited && second == nil || first == nil && second == ErrLimited
		if len(sent) != 1 || !oneLimited || !c.SearchLimit().Safety {
			t.Fatal("two windows spent the final slot", len(sent), first, second)
		}
	})
}

func TestSearchPauseSurvivesOldestSlotExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "5:10:30")
		h.Set("X-Rate-Limit-Ip-State", "3:10:0")
		c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		time.Sleep(11 * time.Second)
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			body := `{"id":"q","result":["one"]}`
			headers := h.Clone()
			headers.Set("X-Rate-Limit-Ip-State", "4:10:0")
			if req.Method == "GET" {
				headers.Set("X-Rate-Limit-Ip-State", "1:10:0")
				body = `{"result":[]}`
			}
			return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		const base = "https://example.invalid"
		if _, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != nil || calls != 2 {
			t.Fatal("first fetch should complete", err, calls)
		}
		deadline := time.Now().Add(30 * time.Second)
		for range 29 {
			time.Sleep(time.Second)
			if g := c.SearchLimit(); !g.Safety || !g.Until.Equal(deadline) {
				t.Fatal("unstable countdown", g)
			}
			if _, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != ErrLimited || calls != 2 {
				t.Fatal("last search was spent", err, calls)
			}
			c.SetLimitExtra(MinLimitExtra)
		}
		time.Sleep(time.Second)
		if c.SearchLimit() != (SearchLimit{}) || calls != 2 {
			t.Fatal(c.SearchLimit(), calls)
		}
		if _, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != nil || calls != 4 {
			t.Fatal(err, calls)
		}
	})
}

func TestSearchHonorsServerCooldown(t *testing.T) {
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
		o, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil)
		if err != ErrLimited || !o.Pending() || calls != 1 {
			t.Fatal(o, err, calls)
		}
		h := http.Header{"Retry-After": {"45"}}
		c.recordLimits(RateFetch, &http.Response{StatusCode: 429, Header: h}, time.Now())
		if g := c.SearchLimit(); g.Safety || time.Until(g.Until) != 45*time.Second {
			t.Fatal(g)
		}
		time.Sleep(30 * time.Second)
		if _, err = c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != ErrLimited || calls != 1 {
			t.Fatal(err, calls)
		}
		if _, err = c.NextOffers(t.Context(), base, "Standard", o, nil); err != ErrLimited || calls != 1 {
			t.Fatal(err, calls)
		}
		time.Sleep(15 * time.Second)
		if g := c.SearchLimit(); g != (SearchLimit{}) {
			t.Fatal(g)
		}
	})
}

func TestTradeLimitsLogAndPenalty(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var buf bytes.Buffer
		prev := slog.Default()
		defer slog.SetDefault(prev)
		slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
		c := New()
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip,Account")
		h.Set("X-Rate-Limit-Ip", "5:10:30,15:60:600")
		h.Set("X-Rate-Limit-Ip-State", "3:10:0,9:60:0")
		h.Set("X-Rate-Limit-Account", "8:10:30")
		h.Set("X-Rate-Limit-Account-State", "1:10:0")
		h.Set("Set-Cookie", "private")
		c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		c.reserveLimits(RateSearch, time.Now())
		h.Set("X-Rate-Limit-Ip-State", "3:10:0,16:60:600")
		h.Set("Retry-After", "300")
		c.recordLimits(RateSearch, &http.Response{StatusCode: 429, Header: h}, time.Now())
		if strings.Contains(buf.String(), "private") {
			t.Fatal("logged private header")
		}
		dec := json.NewDecoder(&buf)
		for _, status := range []int{200, 429} {
			var entry struct {
				Status   int
				Endpoint string
				Windows  []rateLogWindow
				Retry    int `json:"retry_after_s"`
				Pause    int `json:"pause_seconds"`
			}
			if err := dec.Decode(&entry); err != nil || entry.Status != status || entry.Endpoint != "search" || len(entry.Windows) != 3 || entry.Windows[2].Rule != "ACCOUNT" {
				t.Fatal(entry, err)
			}
			if status == 429 && (entry.Retry != 300 || entry.Pause != 600 || entry.Windows[0].Local != 4 || entry.Windows[1] != (rateLogWindow{"IP", 60, 15, 16, 15, 600, 600})) {
				t.Fatal(entry)
			}
		}
		c.SetLimitExtra(MinLimitExtra)
		time.Sleep(599 * time.Second)
		if g := c.SearchLimit(); g.Safety || time.Until(g.Until) != time.Second {
			t.Fatal(g)
		}
		time.Sleep(time.Second)
		if g := c.SearchLimit(); g != (SearchLimit{}) {
			t.Fatal(g)
		}
	})
}

func TestFetchGuardBlocksPagesAndNewSearch(t *testing.T) {
	c := New()
	h := http.Header{}
	h.Set("X-Rate-Limit-Rules", "Ip")
	h.Set("X-Rate-Limit-Ip", "3:10:30")
	h.Set("X-Rate-Limit-Ip-State", "2:10:0")
	c.recordLimits(RateFetch, &http.Response{StatusCode: 200, Header: h}, time.Now())
	c.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("unsafe request sent"); return nil, nil })
	const base = "https://example.invalid"
	if _, err := c.NextOffers(t.Context(), base, "Standard", Offers{remaining: []string{"a"}}, nil); err != ErrLimited {
		t.Fatal(err)
	}
	if _, err := c.SearchOffers(t.Context(), base, "Standard", nil, nil); err != ErrLimited {
		t.Fatal(err)
	}
}

func TestFullWindowNeedsTwoSlotsAndSingleCallRuleRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		h := http.Header{}
		h.Set("X-Rate-Limit-Rules", "Ip")
		h.Set("X-Rate-Limit-Ip", "3:60:600,1:10:30")
		h.Set("X-Rate-Limit-Ip-State", "1:60:0,1:10:0")
		c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		time.Sleep(12 * time.Second)
		if g := c.SearchLimit(); g != (SearchLimit{}) {
			t.Fatal("one-call rule never recovers", g)
		}
		h.Set("X-Rate-Limit-Ip-State", "3:60:0,1:10:0")
		c.recordLimits(RateSearch, &http.Response{StatusCode: 200, Header: h}, time.Now())
		if g := c.SearchLimit(); g.Safety || time.Until(g.Until) != 62*time.Second {
			t.Fatal(g)
		}
		time.Sleep(50 * time.Second)
		if g := c.SearchLimit(); !g.Safety || time.Until(g.Until) != 12*time.Second {
			t.Fatal(g)
		}
		time.Sleep(12 * time.Second)
		if g := c.SearchLimit(); g != (SearchLimit{}) {
			t.Fatal(g)
		}
	})
}
