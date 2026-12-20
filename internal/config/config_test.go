package config

import (
	"os"
	"path/filepath"
	"testing"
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
