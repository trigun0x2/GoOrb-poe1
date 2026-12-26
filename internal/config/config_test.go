package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/localfile"
)

func TestConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "GoOrb", "config.json")
	c, err := Load(path)
	if err != nil || c.Hotkey != "CTRL+D" || c.Leagues[0] != "Standard" {
		t.Fatal(c, err)
	}
	for _, s := range []string{`{"hotkey":"Ctrl+C"}`, `{"leagues":[]}`, `{"leagues":["../A"]}`, `{}` + "!"} {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Fatal(s)
		}
	}
}

func TestCustomLeagues(t *testing.T) {
	const private = "My League (PL12345)"
	names, err := CustomLeagues([]string{" " + private + "\r", "", private, "my league (PL12345)"})
	if err != nil || !slices.Equal(names, []string{private, "my league (PL12345)"}) {
		t.Fatal(names, err)
	}
	for _, bad := range [][]string{{"a/b"}, {"a?b"}, {strings.Repeat("x", 101)}, strings.Split("a b c d e f g h i j k l m n o p q", " ")} {
		if _, err := CustomLeagues(bad); err == nil {
			t.Fatal("invalid names accepted", bad)
		}
	}
	path := filepath.Join(t.TempDir(), "leagues.json")
	if err := localfile.WriteJSON(path, Leagues{Current: []string{"Season"}, Custom: names[:1], Selected: private}); err != nil {
		t.Fatal(err)
	}
	p := LoadLeagues(path, nil)
	if p.Name() != private || p.IsPublic(private) || !slices.Equal(p.Options(nil), []string{"Season", private, "Standard", "Hardcore"}) {
		t.Fatal("private league not restored", p)
	}
	p.Current = []string{"Next Season"}
	p.Normalize(nil)
	if p.Name() != private {
		t.Fatal("a season change dropped the private league", p)
	}
	p.Custom = nil
	p.Normalize(nil)
	if p.Name() != "Next Season" {
		t.Fatal("removed league still selected", p)
	}
}
