package market

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPingTradeSingleRequest(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range tradeHeaders() {
			w.Header()[k] = v
		}
		b, err := io.ReadAll(r.Body)
		if err != nil || r.Method != "POST" || r.URL.Path != "/api/trade2/search/poe2/HC Season" || !strings.Contains(string(b), `"type":"Ruby Ring"`) {
			t.Errorf("unexpected diagnostic request: %s %s %s %v", r.Method, r.URL, b, err)
		}
		switch calls.Add(1) {
		case 1:
			if _, err := io.WriteString(w, `{"id":"private-token","result":["private-id"]}`); err != nil {
				t.Error(err)
			}
		case 2:
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(429)
		default:
			t.Error("extra request")
		}
	}))
	defer server.Close()
	c := New()
	c.http.Transport = server.Client().Transport
	base := server.URL + "/api/trade2"
	sample, err := c.PingTrade(t.Context(), base, "HC Season")
	if err != nil || calls.Load() != 1 || !sample.OK || sample.Status != 200 || sample.Family == "" || sample.TLS <= 0 || sample.Protocol == "" || sample.Total <= 0 {
		t.Fatal(sample, err, calls.Load())
	}
	if data, err := json.Marshal(sample); err != nil || strings.Contains(string(data), "private-") || len(c.listings) != 0 {
		t.Fatal("unexpected listing data in diagnostics or cache", err)
	}
	c.nextRequest = time.Time{}
	limited, err := c.PingTrade(t.Context(), base, "HC Season")
	if !errors.Is(err, ErrLimited) || limited.Status != 429 || limited.TLS <= 0 || limited.OK || calls.Load() != 2 {
		t.Fatal(limited, err, calls.Load())
	}
	paused, err := c.PingTrade(t.Context(), base, "HC Season")
	if !errors.Is(err, ErrLimited) || paused != (RequestTiming{}) || calls.Load() != 2 {
		t.Fatal("replayed earlier timing or sent a request during cooldown", paused, err, calls.Load())
	}
}

func TestPingTradeRejectsRedirect(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	sample, err := New().PingTrade(t.Context(), server.URL, "Standard")
	if err == nil || sample.Status != 307 || calls.Load() != 1 {
		t.Fatal("ping followed a redirect", sample, err, calls.Load())
	}
}
