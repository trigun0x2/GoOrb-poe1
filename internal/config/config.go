// Package config loads and validates GoOrb settings independently of the Windows UI.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/localfile"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

type Config struct {
	Hotkey           string   `json:"hotkey"`
	Leagues          []string `json:"leagues"`
	ListingsURL      string   `json:"listingsURL"`
	OAuthClientID    string   `json:"oauthClientId,omitempty"`
	OAuthRedirectURI string   `json:"oauthRedirectUri,omitempty"`
}

func Load(path string) (Config, error) {
	// v1.0.0 omitted listingsURL. An explicit empty string disables online listings.
	c := Config{Hotkey: "Ctrl+D", Leagues: []string{"Standard", "Hardcore"}, ListingsURL: market.TradeURL}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return c, err
		}
		if err := localfile.WriteJSON(path, c); err != nil {
			return c, err
		}
	} else if err != nil {
		return c, err
	} else if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	c.Hotkey = strings.ToUpper(c.Hotkey)
	if len(c.Hotkey) != 6 || !strings.HasPrefix(c.Hotkey, "CTRL+") || c.Hotkey[5] < 'A' || c.Hotkey[5] > 'Z' || c.Hotkey[5] == 'C' {
		return c, errors.New("hotkey must be Ctrl+A through Ctrl+Z, except Ctrl+C")
	}
	if len(c.Leagues) == 0 {
		return c, errors.New("leagues cannot be empty")
	}
	if c.ListingsURL != "" {
		if err := market.ValidateSource(c.ListingsURL); err != nil {
			return c, err
		}
	}
	for _, league := range c.Leagues {
		if err := trade.ValidateLeague(league); err != nil {
			return c, err
		}
	}
	return c, nil
}
