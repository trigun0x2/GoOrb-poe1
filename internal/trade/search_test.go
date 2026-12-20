package trade

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestURL(t *testing.T) {
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nLost Orb\nRuby Ring\n--------\nItem Level: 82\n--------\n+100(80-120) to maximum Life\n+14% increased Attack Speed\n+10 to Mystery\n--------\nCorrupted")
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	if len(s.Rows) != 5 || s.Rows[0].Min != "90" || s.Rows[0].Max != "" || s.Rows[0].Default(true) != "110" || s.Rows[0].Enabled || !s.Rows[3].Enabled || s.Rows[2].Available() {
		t.Fatal(s.Rows)
	}
	s.Rows[0].Enabled = true
	s.Rows[1].Enabled = true
	s.Rows[2].Enabled = true
	s.Rows[0].Max = ""
	link, err := s.URL("A & B")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Host != "www.pathofexile.com" || u.Path != "/trade2/search/poe2/A & B" || u.Scheme != "https" {
		t.Fatal(link)
	}
	q := u.Query().Get("q")
	if !json.Valid([]byte(q)) {
		t.Fatal(q)
	}
	for _, part := range []string{`"category":{"option":"accessory.ring"}`, `"value":{"min":90}`, `"type":"count"`, `"explicit.stat_3299347043"`, `"twice_corrupted":{"option":"false"}`, `"price":"asc"`} {
		if !strings.Contains(q, part) {
			t.Errorf("missing %s from %s", part, q)
		}
	}
	if strings.Contains(q, "Lost Orb") || strings.Contains(q, "Mystery") || strings.Contains(q, "ilvl") || strings.Contains(q, "Ruby Ring") {
		t.Fatal(q)
	}
	s.SetExact(true)
	if s.Rows[0].Min != "100" || s.Rows[0].Max != "100" {
		t.Fatal(s.Rows)
	}
	for _, bad := range []string{"101", "NaN", "-Inf", "abc"} {
		s.Rows[0].Min = bad
		if _, err := s.URL("Standard"); err == nil {
			t.Error(bad)
		}
	}
}
func TestUnique(t *testing.T) {
	s := New(item.Item{Rarity: "Unique", Name: "Hero's Gift", Base: "Ruby Ring", Mods: []item.Mod{{Text: "-20 to Strength", Better: 1, Value: new(-20.0), IDs: []string{"explicit.stat_4080418644"}}}})
	if s.Rows[0].Min != "-20" || s.Rows[0].Max != "" || s.Rows[0].Enabled {
		t.Fatal(s.Rows)
	}
	link, err := s.URL("Standard")
	raw, _ := url.QueryUnescape(link)
	if err != nil || !strings.Contains(raw, `"name":"Hero's Gift"`) {
		t.Fatal(raw)
	}
	for _, bad := range []string{"/", "..", "", "a?b"} {
		if _, err := s.URL(bad); err == nil {
			t.Error(bad)
		}
	}
}
