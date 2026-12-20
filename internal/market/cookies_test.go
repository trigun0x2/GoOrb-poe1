package market

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ward-sentry/GoOrb/internal/version"
)

func TestAnonymousTradeCookies(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	defer slog.SetDefault(prev)
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	c := New()
	dir := t.TempDir()
	c.EnableLimitHistory(dir, TradeURL)
	calls := 0
	c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.UserAgent() != version.HTTPUserAgent || req.Header.Get("Authorization") != "" {
			t.Fatal("unexpected client identity")
		}
		resp := tradeReply(`{"id":"q","result":["x"]}`)
		resp.Request = req
		switch calls {
		case 1:
			if len(req.Cookies()) != 0 || req.Method != "POST" {
				t.Fatal("first search should be anonymous")
			}
			resp.Header.Add("Set-Cookie", "fixture=private-value; Domain=.pathofexile.com; Secure; HttpOnly; Path=/")
			resp.Header.Add("Set-Cookie", "POESESSID=server-issued; Path=/; Secure; HttpOnly")
			resp.Header.Add("Set-Cookie", "different-path=excluded; Path=/account; Secure")
		case 2:
			if req.Header.Get("Cookie") != "fixture=private-value; POESESSID=server-issued" || req.Method != "GET" {
				t.Fatal("fetch did not send both applicable server cookies")
			}
			resp.StatusCode = 429
			resp.Header = http.Header{"Retry-After": {"600"}}
			resp.Body = io.NopCloser(strings.NewReader("{}"))
		default:
			t.Fatal("unexpected request during cooldown")
		}
		return resp, nil
	})
	if _, err := c.SearchOffers(t.Context(), TradeURL, "Standard", nil, nil); err != ErrLimited || calls != 2 {
		t.Fatal(err, calls)
	}
	if _, err := c.RefreshOffers(t.Context(), TradeURL, "Standard", nil, nil); err != ErrLimited || calls != 2 {
		t.Fatal(err, calls)
	}
	if gate := c.SearchLimit(); !gate.Server || time.Until(gate.Until) < 599*time.Second {
		t.Fatal(gate)
	}
	raw, err := os.ReadFile(c.historyPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"fixture", "private-value", "POESESSID", "server-issued", "excluded"} {
		if strings.Contains(buf.String(), private) || bytes.Contains(raw, []byte(private)) {
			t.Fatal("cookie leaked into diagnostic data")
		}
	}
	for _, want := range []string{
		`"set_cookie_received":true,"cookie_sent":false`, `"set_cookie_received":false,"cookie_sent":true`,
		`"set_cookie_headers":3,"set_cookie_parsed":3,"cookies_sent":0`, `"cookies_sent":2`,
	} {
		if !strings.Contains(buf.String(), want) {
			t.Fatal("missing cookie diagnostics", want)
		}
	}
	restarted := New()
	restarted.EnableLimitHistory(dir, TradeURL)
	u, _ := url.Parse(TradeURL + "/fetch/x")
	if len(restarted.http.Jar.Cookies(u)) != 0 {
		t.Fatal("cookies crossed client boundary")
	}
	if !restarted.SearchLimit().Server {
		t.Fatal("restart lost the server cooldown")
	}
}

// Exercise the real HTTP/2 transport against a loopback TLS server. The URL
// seen by the cookie jar remains the production URL on both legs.
func TestTradeSessionLifecycle(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Error("expected HTTP/2")
		}
		var want, set string
		switch r.URL.Path {
		case "/api/trade2/search/poe2/Standard":
			set = "POESESSID=first; Path=/; Secure; HttpOnly"
		case "/api/trade2/fetch/a":
			want, set = "POESESSID=first", "POESESSID=second; Path=/; Secure; HttpOnly"
		case "/api/trade2/fetch/b":
			want, set = "POESESSID=second", "POESESSID=; Max-Age=0; Path=/; Secure"
		case "/api/trade2/fetch/c":
			// The session was cleared by the previous response.
		default:
			t.Error("unexpected request")
		}
		if r.Header.Get("Cookie") != want {
			t.Error("session did not follow the preceding Set-Cookie at", r.URL.Path)
		}
		if set != "" {
			w.Header().Set("Set-Cookie", set)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	c := New()
	local, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		r := req.Clone(req.Context())
		r.URL.Host, r.Host = local.Host, local.Host
		return server.Client().Transport.RoundTrip(r)
	})
	for i, path := range []string{"/search/poe2/Standard", "/fetch/a", "/fetch/b", "/fetch/c"} {
		method := http.MethodGet
		if i == 0 {
			method = http.MethodPost
		}
		req, err := http.NewRequestWithContext(t.Context(), method, TradeURL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := resp.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if (len(resp.Request.Cookies()) == 1) != (i == 1 || i == 2) {
			t.Fatal("sent-cookie diagnostic disagrees with the server", path)
		}
	}
}

func TestListingCookieScope(t *testing.T) {
	jar := New().http.Jar
	parse := func(s string) *url.URL {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	search := parse(TradeURL + "/search/poe2/Standard")
	fetch := parse(TradeURL + "/fetch/x?realm=poe2&query=test")
	ck := &http.Cookie{Name: "test", Value: "v", Path: "/", Domain: ".pathofexile.com"}
	jar.SetCookies(search, []*http.Cookie{ck})
	for _, s := range []string{
		"http://www.pathofexile.com/api/trade2/fetch/x",
		"https://www.pathofexile.com:1234/api/trade2/fetch/x",
		"https://api.pathofexile.com/api/trade2/fetch/x",
		"https://www.pathofexile.com.example.org/api/trade2/fetch/x",
		"https://www.pathofexile.com/oauth/token",
		TradeURL + "/fetch/%2e%2e/account", TradeURL + "/exchange/poe2/Standard",
		endpoint,
	} {
		u := parse(s)
		if len(jar.Cookies(u)) != 0 {
			t.Fatal("outside trade boundary", s)
		}
		jar.SetCookies(u, []*http.Cookie{{Name: "other", Value: "v", Path: "/", Domain: ".pathofexile.com"}})
	}
	if got := jar.Cookies(fetch); len(got) != 1 || got[0].Name != "test" {
		t.Fatal("failed to isolate external cookie")
	}
	ck.MaxAge = -1
	jar.SetCookies(fetch, []*http.Cookie{ck})
	if len(jar.Cookies(search)) != 0 {
		t.Fatal("cookie deletion ignored")
	}
}
