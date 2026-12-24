package trade

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestTradeSourceSelection(t *testing.T) {
	it := item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Rare"}
	it.Mods = []item.Mod{it.ParseMod("+30% to Fire Resistance", item.Mod{Kind: "crafted"})}
	s := New(it)
	r := &s.Rows[0]
	r.Min, r.Max = "2", "4"
	const original = "crafted.stat_3372524247"
	lot := Listing{values: map[string]*float64{"explicit.stat_3372524247": new(3.0)}}
	for _, kind := range []string{"crafted", "any", "crafted", "any"} {
		r.ToggleSource()
		body, err := s.Payload()
		if err != nil || !r.Enabled || r.Min != "2" || r.Max != "4" || r.FilterSource() != kind || r.ColumnKey() != original || it.Mods[0].IDs[0] != original {
			t.Fatal(kind, err, r)
		}
		for _, source := range []string{"explicit", "fractured", "crafted", "implicit"} {
			want := source == kind || kind == "any"
			if strings.Contains(string(body), `"`+source+`.stat_3372524247"`) != want {
				t.Fatal(kind, string(body))
			}
		}
		if _, ok := lot.Roll(*r); ok != (kind == "any") {
			t.Fatal(kind, ok)
		}
	}
}

func TestAnyMatchingRoll(t *testing.T) {
	it := item.Item{Base: "Ruby Ring", Class: "Rings", Rarity: "Rare"}
	it.Mods = []item.Mod{it.ParseMod("+10 to maximum Life", item.Mod{Kind: "implicit"})}
	s := New(it)
	s.Rows = s.Rows[:1]
	r := &s.Rows[0]
	r.Enabled = true
	x := Listing{Online: true, Instant: true, base: it.Base, rarity: it.Rarity, values: map[string]*float64{
		"implicit.stat_3299347043": new(10.0), "explicit.stat_3299347043": new(95.0),
	}}
	for _, tc := range []struct {
		min, max string
		want     float64
		ok       bool
	}{
		{"80", "", 95, true}, {"", "10", 10, true}, {"11", "94", 0, false},
		{"10", "95", 10, true}, {"95", "95", 95, true}, {"96", "90", 0, false},
	} {
		r.Min, r.Max = tc.min, tc.max
		got, ok := x.Roll(*r)
		if got != tc.want || ok != tc.ok || (len(s.Match([]Listing{x})) == 1) != tc.ok {
			t.Fatal(tc, got, ok)
		}
	}
	r.Min, r.Max, r.Invert = "-100", "-90", true
	if v, ok := x.Roll(*r); !ok || v != -95 {
		t.Fatal(v, ok)
	}
}

func TestAnyFracturedPreset(t *testing.T) {
	it := item.Item{Base: "Ruby Ring", Class: "Rings", Rarity: "Rare", Unidentified: true}
	it.Mods = []item.Mod{it.ParseMod("+10 to maximum Life", item.Mod{Kind: "implicit"})}
	s := New(it)
	s.Rows = s.Rows[:1]
	r := &s.Rows[0]
	x := Listing{Online: true, Instant: true, base: it.Base, rarity: it.Rarity, fractured: true, values: map[string]*float64{"fractured.stat_3299347043": new(95.0)}}
	for _, anySource := range []bool{false, true} {
		r.ToggleSource()
		r.Min, r.Max = "80", ""
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), "fractured_item") || len(s.Match([]Listing{x})) != 0 || (r.FilterSource() == "any") != anySource {
			t.Fatal(anySource, err, string(body))
		}
	}
}

func TestAnySameSourcesAcrossLanguages(t *testing.T) {
	for _, text := range []string{"+15% to Fire Resistance", "+15% к сопротивлению огню"} {
		it := item.Item{Base: "Ruby Ring", Class: "Rings", Rarity: "Rare"}
		it.Mods = []item.Mod{it.ParseMod(text, item.Mod{Kind: "implicit"})}
		s := New(it)
		s.Rows[0].Enabled = true
		body, err := s.Payload()
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{"implicit", "explicit", "fractured", "crafted"} {
			if !strings.Contains(string(body), kind+".stat_3372524247") {
				t.Fatal(text, kind, string(body))
			}
		}
	}
}

func TestOriginalExplicitHasNoSourceSelector(t *testing.T) {
	it := item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Rare"}
	it.Mods = []item.Mod{it.ParseMod("+30% to Fire Resistance", item.Mod{Kind: "explicit"})}
	s := New(it)
	r := &s.Rows[0]
	if r.ColumnKey() != "explicit.stat_3372524247" || r.CanSwitchSource() {
		t.Fatal(r)
	}
}

func TestStatRulePayload(t *testing.T) {
	for _, tc := range []struct{ kind, text, id, bound string }{
		{"explicit", "12% reduced maximum Life", "983749596", "-12"},
		{"explicit", "12% уменьшение максимума здоровья", "983749596", "-12"},
		{"explicit", "20% reduced Flask Charges used", "644456512", "20"},
		{"explicit", "20% increased Flask Charges used", "644456512", "-20"},
		{"explicit", "Regenerate 2.5 Life per second", "3325883026", "2.5"},
		{"crafted", "24(23-25)% increased Attack Speed", "681332047", "24"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			m := item.ParseMod(tc.text, item.Mod{Kind: tc.kind})
			s := New(item.Item{Class: "Rings", Rarity: "Rare", Mods: []item.Mod{m}})
			s.SetBounds(BoundExact)
			s.Rows[0].Enabled = true
			body, err := s.Payload()
			want := `"id":"` + tc.kind + ".stat_" + tc.id + `"`
			bounds := `"value":{"max":` + tc.bound + `,"min":` + tc.bound + `}`
			if err != nil || !strings.Contains(string(body), want) || !strings.Contains(string(body), bounds) {
				t.Fatal(string(body), err)
			}
		})
	}
}

func TestCandidateActivation(t *testing.T) {
	const id = "fractured.stat_215882879"
	defer item.SetTradeStats(nil)
	parse := func(text string) Search {
		it, err := item.Parse("Item Class: Rings\nRarity: Rare\nAudit\nGold Ring\n--------\n{ Fractured Suffix Modifier }\n" + text)
		if err != nil || len(it.Mods) != 1 || it.Mods[0].CandidateID != id {
			t.Fatal(it, err)
		}
		return New(it)
	}
	const en = "7(7-9)% increased Area of Effect during Effect"
	item.SetTradeStats(map[string]int{"implicit.stat_215882879": 1, "explicit.stat_538848803": 1, id: 2})
	before := parse(en)
	if !before.Rows[0].Pending || before.Rows[0].Available() {
		t.Fatal(before.Rows)
	}
	item.SetTradeStats(map[string]int{id: 1})
	for _, text := range []string{en, "7(7-9)% увеличение области действия во время действия эффекта"} {
		s := parse(text)
		r := &s.Rows[0]
		if r.Pending || !r.Available() || r.Min != "7" || r.Max != "" {
			t.Fatal(r)
		}
		r.Enabled = true
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), id) || !strings.Contains(string(body), `"min":7`) {
			t.Fatal(string(body), err)
		}
		item.SetTradeStats(map[string]int{})
		if !s.Rows[0].Available() || before.Rows[0].Available() || parse(en).Rows[0].Available() {
			t.Fatal("snapshot leaked across searches")
		}
		item.SetTradeStats(map[string]int{id: 1})
	}
}

func TestURL(t *testing.T) {
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nLost Orb\nRuby Ring\n--------\nItem Level: 82\n--------\n+100(80-120) to maximum Life\n+14% Chance to Block Attack Damage\n+10 to Mystery\n--------\nCorrupted")
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	s.SetBounds(BoundSuggested)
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
	if err != nil || u.Host != "www.pathofexile.com" || u.Path != "/trade/search/A & B" || u.Scheme != "https" {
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
	s.SetBounds(BoundExact)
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
