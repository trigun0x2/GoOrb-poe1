package poeauth

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func localURL(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	uri := "http://" + l.Addr().String() + "/callback"
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return uri
}

func TestLogin(t *testing.T) {
	for _, tc := range []struct {
		name  string
		want  error
		calls int
	}{
		{"success", nil, 2}, {"denied", ErrDenied, 0}, {"token error", ErrToken, 1},
		{"wrong scope", ErrToken, 1}, {"redirect", ErrProfile, 2}, {"invalid profile", ErrProfile, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			uri := localURL(t)
			var challenge string
			open := func(link string) error {
				u, err := url.Parse(link)
				if err != nil {
					t.Fatal(err)
				}
				q := u.Query()
				challenge = q.Get("code_challenge")
				if !strings.HasPrefix(link, authorizeURL+"?") || q.Get("client_id") != "goorb-test" || q.Get("redirect_uri") != uri ||
					q.Get("response_type") != "code" || q.Get("scope") != "account:profile" || q.Get("code_challenge_method") != "S256" ||
					len(challenge) != 43 || q.Has("code_verifier") || q.Has("client_secret") || len(q.Get("state")) < 22 {
					t.Fatal("incorrect authorization request")
				}
				send := func(query string, status int) {
					req, _ := http.NewRequestWithContext(ctx, "GET", uri+"?"+query, nil)
					res, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					defer func() {
						if err := res.Body.Close(); err != nil {
							t.Error(err)
						}
					}()
					body, err := io.ReadAll(res.Body)
					if err != nil || res.StatusCode != status || res.Header.Get("Cache-Control") != "no-store" || strings.Contains(string(body), "test-code") {
						t.Fatal("callback", res.StatusCode, err)
					}
				}
				send("state=unrelated&code=test-code", 400)
				state := "state=" + q.Get("state")
				send(state+"&code=one&code=two", 400)
				if tc.name == "denied" {
					send(state+"&error=access_denied", 200)
				} else {
					send(state+"&code=test-code", 200)
				}
				return nil
			}
			calls := 0
			mock := roundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				if !strings.HasPrefix(req.UserAgent(), "OAuth goorb-test/") || len(req.Cookies()) != 0 {
					t.Fatal("identity or cookies")
				}
				resp := &http.Response{StatusCode: 200, Header: make(http.Header)}
				resp.Header.Set("Content-Type", "application/json")
				var body string
				switch req.URL.String() {
				case tokenURL:
					if calls != 1 || req.Method != "POST" || req.Header.Get("Authorization") != "" || req.ParseForm() != nil ||
						req.Form.Get("code") != "test-code" || req.Form.Get("grant_type") != "authorization_code" || req.Form.Has("client_secret") ||
						req.Form.Get("client_id") != "goorb-test" || req.Form.Get("scope") != scope || req.Form.Get("redirect_uri") != uri ||
						oauth2.S256ChallengeFromVerifier(req.Form.Get("code_verifier")) != challenge {
						t.Fatal("invalid code exchange")
					}
					body = `{"access_token":"fake-token","token_type":"bearer","scope":"account:profile","expires_in":3600}`
					if tc.name == "wrong scope" {
						body = strings.Replace(body, scope, "account:characters", 1)
					}
					if tc.name == "token error" {
						resp.StatusCode = 400
						body = `{"error":"invalid_grant","error_description":"test-code"}`
					}
				case profileURL:
					if calls != 2 || req.Method != "GET" || req.Header.Get("Authorization") != "Bearer fake-token" {
						t.Fatal("invalid profile request")
					}
					body = `{"name":"Тест#1234"}`
					if tc.name == "redirect" {
						resp.StatusCode = 307
						resp.Header.Set("Location", "https://www.pathofexile.com/api/trade2")
					}
					if tc.name == "invalid profile" {
						body = `{"name":"bad\u0000profile"}`
					}
				default:
					t.Fatal("unexpected OAuth destination")
				}
				resp.Body = io.NopCloser(strings.NewReader(body))
				return resp, nil
			})
			name, err := signIn(ctx, "goorb-test", uri, open, mock)
			if err != tc.want || calls != tc.calls || (err == nil && name != "Тест#1234") || (err != nil && name != "") {
				t.Fatal(name, err, calls)
			}
		})
	}
}

func TestInvalidRedirectAndCancel(t *testing.T) {
	for _, uri := range []string{"http://0.0.0.0:8080/callback", "http://127.0.0.1:0/callback", "http://127.0.0.1:8080/callback?a=b", "http://127.0.0.1:8080@other.invalid/callback", "http://localhost:8080/callback"} {
		if _, err := SignIn(t.Context(), "goorb-test", uri, func(string) error { t.Fatal("unexpected browser"); return nil }); err != ErrConfig {
			t.Fatal(uri, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	uri := localURL(t)
	_, err := SignIn(ctx, "goorb-test", uri, func(string) error { cancel(); return nil })
	if err != context.Canceled {
		t.Fatal(err)
	}
	u, _ := url.Parse(uri)
	l, err := net.Listen("tcp4", u.Host)
	if err != nil {
		t.Fatal("listener still running", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}
