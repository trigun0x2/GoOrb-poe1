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
	"testing/synctest"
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
		case "/api/trade/search/Standard":
			set = "POESESSID=first; Path=/; Secure; HttpOnly"
		case "/api/trade/fetch/a":
			want, set = "POESESSID=first", "POESESSID=second; Path=/; Secure; HttpOnly"
		case "/api/trade/fetch/b":
			want, set = "POESESSID=second", "POESESSID=; Max-Age=0; Path=/; Secure"
		case "/api/trade/fetch/c":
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
	for i, path := range []string{"/search/Standard", "/fetch/a", "/fetch/b", "/fetch/c"} {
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
	search := parse(TradeURL + "/search/Standard")
	fetch := parse(TradeURL + "/fetch/x?query=test")
	ck := &http.Cookie{Name: "test", Value: "v", Path: "/", Domain: ".pathofexile.com"}
	jar.SetCookies(search, []*http.Cookie{ck})
	for _, s := range []string{
		"http://www.pathofexile.com/api/trade/fetch/x",
		"https://www.pathofexile.com:1234/api/trade/fetch/x",
		"https://api.pathofexile.com/api/trade/fetch/x",
		"https://www.pathofexile.com.example.org/api/trade/fetch/x",
		"https://www.pathofexile.com/oauth/token",
		TradeURL + "/fetch/%2e%2e/account", TradeURL + "/exchange/Standard",
		leaguesURL,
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

func TestPrivateLeagueSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const (
			private = "My League (PL12345)"
			id      = "0123456789abcdef0123456789abcdef"
		)
		var buf bytes.Buffer
		prev := slog.Default()
		defer slog.SetDefault(prev)
		slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
		var sent []string
		c := New()
		c.guardDisabled = true
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			sent = append(sent, req.Header.Get("Cookie"))
			resp := tradeReply(`{"id":"q","result":[]}`)
			resp.Request = req
			resp.Header.Add("Set-Cookie", "POESESSID=anonymous; Path=/; Secure; HttpOnly")
			resp.Header.Add("Set-Cookie", "edge=1; Path=/; Secure")
			return resp, nil
		})
		search := func(base, league string) string {
			t.Helper()
			sent = nil
			if _, err := c.SearchOffers(t.Context(), base, league, nil, nil); err != nil || len(sent) != 1 {
				t.Fatal(err, sent)
			}
			return sent[0]
		}
		c.SetPrivateLeagues([]string{private})
		if got := search(TradeURL, private); got != "" {
			t.Fatal("cookie without a session", got)
		}
		c.SetSession(id)
		if got := search(TradeURL, private); got != "POESESSID="+id {
			t.Fatal("session missing or duplicated", got)
		}
		if got := search(TradeURL, private); got != "edge=1; POESESSID="+id {
			t.Fatal("reply replaced the session", got)
		}
		for _, league := range []string{"Standard", "Other (PL2)"} {
			if got := search(TradeURL, league); strings.Contains(got, id) {
				t.Fatal("session sent for another league", got)
			}
		}
		for _, base := range []string{"https://proxy.example/api/trade", "http://localhost:8080"} {
			if got := search(base, private); got != "" {
				t.Fatal("session sent to a custom source", got)
			}
		}
		for _, link := range []string{"http://www.pathofexile.com/api/trade/search/x", "https://www.pathofexile.com/my-account", "https://pathofexile.com/api/trade/search/x", "https://www.pathofexile.com.example/api/trade/search/x"} {
			u, err := url.Parse(link)
			if err != nil || len(c.sessionJar(private).Cookies(u)) != 0 {
				t.Fatal("session outside the trade routes", link, err)
			}
		}
		c.SetSession("")
		if got := search(TradeURL, private); strings.Contains(got, id) {
			t.Fatal("forgotten session still sent", got)
		}
		if strings.Contains(buf.String(), id) {
			t.Fatal("session leaked into the log")
		}
	})
}

func TestPrivateLeagueFetchUsesSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const id = "0123456789abcdef0123456789abcdef"
		c := New()
		c.SetPrivateLeagues([]string{"L (PL1)"})
		c.SetSession(id)
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			if req.Header.Get("Cookie") != "POESESSID="+id {
				t.Fatal("missing session", req.Method, req.Header.Get("Cookie"))
			}
			body := `{"id":"q","result":["x"]}`
			if req.Method == http.MethodGet {
				body = `{"result":[null]}`
			}
			return tradeReply(body), nil
		})
		if _, err := c.SearchOffers(t.Context(), TradeURL, "L (PL1)", nil, nil); err != nil || calls != 2 {
			t.Fatal(err, calls)
		}
	})
}

func TestParseSession(t *testing.T) {
	const id = "0123456789abcdef0123456789ABCDEF"
	for _, text := range []string{id, " " + id + "\r\n", "POESESSID=" + id, "POESESSID=" + id + ";", `"` + id + `"`} {
		if got, ok := ParseSession(text); !ok || got != id {
			t.Fatal(text, got)
		}
	}
	for _, text := range []string{"", "password", id + "0", id[1:], id[:31] + "g", id + "; other=1", id[:31] + "\n"} {
		if got, ok := ParseSession(text); ok {
			t.Fatal("accepted", text, got)
		}
	}
}
