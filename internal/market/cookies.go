package market

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

const TradeURL = "https://www.pathofexile.com/api/trade"

// Each client starts empty. Only trade responses populate this in-memory jar.
// Even a domain-wide cookie must stay on the original trade routes.
type listingCookies struct{ jar *cookiejar.Jar }

func listingURL(u *url.URL) bool {
	if u.User != nil || u.Opaque != "" || path.Clean(u.Path) != u.Path {
		return false
	}
	s := u.String()
	return strings.HasPrefix(s, TradeURL+"/search/") || strings.HasPrefix(s, TradeURL+"/fetch/")
}

func (c listingCookies) Cookies(u *url.URL) []*http.Cookie {
	if !listingURL(u) {
		return nil
	}
	return c.jar.Cookies(u)
}

func (c listingCookies) SetCookies(u *url.URL, cookies []*http.Cookie) {
	if listingURL(u) {
		// Let net/http handle scope, expiry, replacement and deletion, including
		// session cookies issued to GoOrb before any login.
		c.jar.SetCookies(u, cookies)
	}
}

const sessionCookie = "POESESSID"

var sessionID = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

// ParseSession accepts the cookie's value, with or without its name.
func ParseSession(text string) (string, bool) {
	text = strings.TrimSpace(text)
	text = strings.TrimSpace(strings.TrimPrefix(text, sessionCookie+"="))
	text = strings.Trim(text, `"; `)
	return text, sessionID.MatchString(text)
}

// sessionCookies adds the user's own session to private league searches. It has
// a separate jar, so public searches stay anonymous. listingURL keeps the
// session on the official trade routes over HTTPS.
type sessionCookies struct {
	listingCookies
	id string
}

func (c *sessionCookies) Cookies(u *url.URL) []*http.Cookie {
	if !listingURL(u) {
		return nil
	}
	return append(c.listingCookies.Cookies(u), &http.Cookie{Name: sessionCookie, Value: c.id})
}

// Never let a reply replace the user's session with an anonymous one.
func (c *sessionCookies) SetCookies(u *url.URL, cookies []*http.Cookie) {
	c.listingCookies.SetCookies(u, slices.DeleteFunc(slices.Clone(cookies), func(k *http.Cookie) bool {
		return strings.EqualFold(k.Name, sessionCookie)
	}))
}

// SetSession stores the user's trade session in memory. Empty removes it.
func (c *Client) SetSession(id string) {
	var session *sessionCookies
	if sessionID.MatchString(id) {
		jar, _ := cookiejar.New(nil)
		session = &sessionCookies{listingCookies{jar}, id}
	}
	c.mu.Lock()
	c.session = session
	c.mu.Unlock()
}

// SetPrivateLeagues names the only leagues whose searches use the session.
func (c *Client) SetPrivateLeagues(names []string) {
	c.mu.Lock()
	c.privateLeagues = slices.Clone(names)
	c.mu.Unlock()
}

func (c *Client) sessionJar(league string) http.CookieJar {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil || !slices.Contains(c.privateLeagues, league) {
		return nil
	}
	return c.session
}
