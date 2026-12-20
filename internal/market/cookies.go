package market

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"strings"
)

const TradeURL = "https://www.pathofexile.com/api/trade2"

// Each client starts empty. Only trade responses populate this in-memory jar.
// Even a domain-wide cookie must stay on the original trade routes.
type listingCookies struct{ jar *cookiejar.Jar }

func listingURL(u *url.URL) bool {
	if u.User != nil || u.Opaque != "" || path.Clean(u.Path) != u.Path {
		return false
	}
	s := u.String()
	return strings.HasPrefix(s, TradeURL+"/search/poe2/") || strings.HasPrefix(s, TradeURL+"/fetch/")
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
