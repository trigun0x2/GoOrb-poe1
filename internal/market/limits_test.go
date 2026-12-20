package market

import (
	"io"
	"net/http"
	"strings"
	"testing"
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
	if len(s.Windows) != 2 || len(f.Windows) != 3 || s.Windows[0] != (RateWindow{"IP", 4, 5, 10 * time.Second}) || f.Windows[0] != (RateWindow{"ACCOUNT", 11, 12, 5 * time.Second}) || f.Windows[2].Used != 7 || !s.RetryUntil.IsZero() {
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
		{200, "3:10:0", "", 10 * time.Second, 1},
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
