// Package poeauth verifies the current user's Path of Exile profile.
// No credentials leave this package, including on failure.
package poeauth

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/version"
	"golang.org/x/oauth2"
)

const (
	authorizeURL = "https://www.pathofexile.com/oauth/authorize"
	tokenURL     = "https://www.pathofexile.com/oauth/token"
	profileURL   = "https://api.pathofexile.com/profile"
	scope        = "account:profile"
)

var (
	ErrConfig       = errors.New("invalid OAuth client or redirect URI")
	ErrListen       = errors.New("OAuth callback port unavailable")
	ErrBrowser      = errors.New("cannot open authorization page")
	ErrDenied       = errors.New("authorization declined")
	ErrToken        = errors.New("OAuth code exchange failed")
	ErrProfile      = errors.New("profile check failed")
	clientIDPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,128}$`)
)

func SignIn(ctx context.Context, id, redirect string, open func(string) error) (string, error) {
	return signIn(ctx, id, redirect, open, http.DefaultTransport)
}

func signIn(ctx context.Context, id, redirect string, open func(string) error, transport http.RoundTripper) (string, error) {
	u, err := url.Parse(redirect)
	if err != nil || !clientIDPattern.MatchString(id) || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil ||
		u.Path == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(redirect, "#") {
		return "", ErrConfig
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return "", ErrConfig
	}

	cfg := oauth2.Config{ClientID: id, RedirectURL: redirect, Scopes: []string{scope}, Endpoint: oauth2.Endpoint{
		AuthURL: authorizeURL, TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams,
	}}
	state, verifier := rand.Text(), oauth2.GenerateVerifier()
	link := cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
	code, err := callback(ctx, u, state, func() error { return open(link) })
	if err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}

	// No retries or redirects for requests carrying an authorization code or token.
	client := &http.Client{Timeout: 10 * time.Second, Transport: identifiedTransport{id, transport},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, client)
	token, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier), oauth2.SetAuthURLParam("scope", scope))
	// OAuth errors may include response bodies. Return only known errors to the UI.
	if err != nil || !token.Valid() || !strings.EqualFold(token.Type(), "bearer") || (token.Extra("scope") != nil && token.Extra("scope") != scope) {
		return "", ErrToken
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, profileURL, nil)
	token.SetAuthHeader(req)
	resp, err := client.Do(req)
	if err != nil {
		return "", ErrProfile
	}
	defer func() { _ = resp.Body.Close() }()
	var profile struct {
		Name string `json:"name"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&profile) != nil ||
		strings.TrimSpace(profile.Name) == "" || len(profile.Name) > 128 || strings.ContainsFunc(profile.Name, unicode.IsControl) {
		return "", ErrProfile
	}
	return profile.Name, nil
}

type identifiedTransport struct {
	id   string
	base http.RoundTripper
}

func (t identifiedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("User-Agent", "OAuth "+t.id+"/"+version.Number+" (contact: https://github.com/ward-sentry/GoOrb/issues)")
	r.Header.Set("Accept", "application/json")
	return t.base.RoundTrip(r)
}

// Listen only during a user-initiated login. Ignore unrelated browser requests
// (including a bad state) so they cannot consume the real callback.
func callback(ctx context.Context, u *url.URL, state string, open func() error) (string, error) {
	ln, err := net.Listen("tcp4", u.Host)
	if err != nil {
		return "", ErrListen
	}
	codes := make(chan string, 1)
	var received atomic.Bool
	srv := &http.Server{ReadHeaderTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second, MaxHeaderBytes: 16 << 10,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			q, err := url.ParseQuery(r.URL.RawQuery)
			if err != nil || r.Method != http.MethodGet || r.Host != u.Host || r.URL.Path != u.Path ||
				len(q["state"]) != 1 || q.Get("state") != state ||
				len(q["code"])+len(q["error"]) != 1 || (q.Get("code") == "" && q.Get("error") == "") || !received.CompareAndSwap(false, true) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			const message = "GoOrb · You can close this tab and return to GoOrb.\nМожно закрыть вкладку и вернуться в GoOrb."
			w.Header().Set("Content-Length", strconv.Itoa(len(message)))
			_, _ = io.WriteString(w, message)
			// Let the browser receive the response before the listener is stopped.
			_ = http.NewResponseController(w).Flush()
			codes <- q.Get("code")
		})}
	// Serve owns the listener. Wait for it to close even when opening the browser fails.
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = srv.Serve(ln)
	}()
	defer func() {
		_ = srv.Close()
		<-stopped
	}()
	if err := open(); err != nil {
		return "", ErrBrowser
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-stopped:
		return "", ErrListen
	case code := <-codes:
		if code == "" {
			return "", ErrDenied
		}
		return code, nil
	}
}
