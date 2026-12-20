// Package version provides the release number used by the UI and HTTP client.
package version

const (
	Number        = "1.3.14"
	HTTPEngine    = "Go net/http"
	UserAgent     = "GoOrb/" + Number
	Repository    = "https://github.com/ward-sentry/GoOrb"
	HTTPUserAgent = UserAgent + " (+" + Repository + ")"
)
