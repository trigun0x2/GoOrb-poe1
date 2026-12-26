// Package version provides the release number used by the UI and HTTP client.
package version

const (
	Number        = "1.10.0"
	HTTPEngine    = "Go net/http"
	UserAgent     = "GoOrb-PoE1/" + Number
	Repository    = "https://github.com/trigun0x2/GoOrb-poe1"
	HTTPUserAgent = UserAgent
)
