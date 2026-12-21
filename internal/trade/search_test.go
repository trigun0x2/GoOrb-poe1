package trade

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestTradeSourceSelection(t *testing.T) {
	it := item.Item{Class: "Crossbows", Base: "Infernal Crossbow", Rarity: "Rare"}
	it.Mods = []item.Mod{it.ParseMod("+3 to Level of all Attack Skills", item.Mod{Kind: "crafted"})}
	s := New(it)
	r := &s.Rows[0]
	r.Min, r.Max = "2", "4"
	const original = "crafted.stat_3035140377"
	lot := Listing{values: map[string]*float64{"explicit.stat_3035140377": new(3.0)}}
	for _, kind := range []string{"any", "crafted", "any", "crafted"} {
		r.ToggleSource()
		body, err := s.Payload()
		if err != nil || !r.Enabled || r.Min != "2" || r.Max != "4" || r.FilterSource() != kind || r.ColumnKey() != original || it.Mods[0].IDs[0] != original {
			t.Fatal(kind, err, r)
		}
		for _, source := range []string{"explicit", "fractured", "crafted", "implicit"} {
			want := source == kind || kind == "any" && source != "implicit"
			if strings.Contains(string(body), `"`+source+`.stat_3035140377"`) != want {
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
	r.ToggleSource()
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
	for _, anySource := range []bool{true, false} {
		r.ToggleSource()
		r.Min, r.Max = "80", ""
		body, err := s.Payload()
		if err != nil || strings.Contains(string(body), "fractured_item") == anySource || (len(s.Match([]Listing{x})) == 1) != anySource {
			t.Fatal(anySource, err, string(body))
		}
	}
}

func TestAnySameSourcesAcrossLanguages(t *testing.T) {
	for _, text := range []string{"15% chance to inflict Bleeding on Hit", "15% шанс наложить кровотечение при нанесении удара"} {
		it := item.Item{Base: "Ruby Ring", Class: "Rings", Rarity: "Rare"}
		it.Mods = []item.Mod{it.ParseMod(text, item.Mod{Kind: "implicit"})}
		s := New(it)
		s.Rows[0].ToggleSource()
		body, err := s.Payload()
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{"implicit", "explicit", "rune", "enchant"} {
			if !strings.Contains(string(body), kind+".stat_1519615863") {
				t.Fatal(text, kind, string(body))
			}
		}
	}
}

func TestSourceWithFixedNumbers(t *testing.T) {
	for _, text := range []string{"10% chance for Skills to retain 40% of Glory on use", "10% шанс сохранить 40% Славы при использовании умений"} {
		it := item.Item{Base: "Infernal Crossbow", Class: "Crossbows", Rarity: "Rare"}
		it.Mods = []item.Mod{it.ParseMod(text, item.Mod{Kind: "crafted"})}
		s := New(it)
		r := &s.Rows[0]
		r.ToggleSource()
		if r.Original() != 10 || len(it.Mods[0].Rolls) != 1 || r.FilterSource() != "any" || len(r.filterIDs()) != 3 {
			t.Fatal(text, r, it.Mods)
		}
	}
}

func TestUnavailableCraftedDoesNotSearchExplicit(t *testing.T) {
	it := item.Item{Base: "Infernal Crossbow", Class: "Crossbows", Rarity: "Rare"}
	it.Mods = []item.Mod{it.ParseMod("15% chance when you Reload a Crossbow to be immediate", item.Mod{Kind: "crafted"})}
	s := New(it)
	r := &s.Rows[0]
	r.ToggleSource()
	if r.Available() || r.Enabled || r.CanSwitchSource() || r.Kind != "crafted" || r.Label != it.Mods[0].Text {
		t.Fatal(r)
	}
}

func TestOriginalExplicitHasNoSourceSelector(t *testing.T) {
	it := item.Item{Class: "Crossbows", Base: "Infernal Crossbow", Rarity: "Rare"}
	it.Mods = []item.Mod{it.ParseMod("+3 to Level of all Attack Skills", item.Mod{Kind: "explicit"})}
	s := New(it)
	r := &s.Rows[0]
	if r.ColumnKey() != "explicit.stat_3035140377" || r.CanSwitchSource() {
		t.Fatal(r)
	}
}

func TestMapModifierContext(t *testing.T) {
	for _, text := range []string{
		"5% increased Quantity of Items found in this Area",
		"5% увеличение количества найденных предметов в этой области",
	} {
		it := item.Item{Class: "Waystones", Rarity: "Rare"}
		it.Mods = []item.Mod{it.ParseMod(text, item.Mod{Kind: "implicit"}), it.ParseMod(text, item.Mod{Kind: "explicit"})}
		s := New(it)
		if len(s.Rows) < 2 || s.Rows[0].Label != text || s.Rows[0].Available() || !s.Rows[1].Available() {
			t.Fatal(s.Rows)
		}
	}
}

func TestUniqueVariantSelection(t *testing.T) {
	for _, base := range []string{"Ornate Ringmail", "Runemastered Ornate Ringmail"} {
		t.Run(base, func(t *testing.T) {
			it, err := item.Parse("Item Class: Body Armours\nRarity: Unique\nLoreweave\n" + base +
				"\n--------\n{ Unique Modifier }\n+100 to Accuracy Rating\n{ Unique Modifier }\nGain 12% of Damage as Extra Chaos Damage")
			if err != nil || len(it.Mods) != 2 || len(it.Mods[0].IDs) != 2 {
				t.Fatal(it, err)
			}
			s := New(it)
			if s.Rows[0].Variant || s.Rows[0].Enabled || !s.Rows[1].Variant || !s.Rows[1].Enabled {
				t.Fatal(s.Rows)
			}
			body, err := s.Payload()
			if err != nil || !strings.Contains(string(body), it.Mods[1].IDs[0]) {
				t.Fatal(string(body), err)
			}
			for _, id := range it.Mods[0].IDs {
				if strings.Contains(string(body), id) {
					t.Fatalf("fixed stat %s in default search: %s", id, body)
				}
			}
		})
	}
}

func TestChoiceAmongManyRolls(t *testing.T) {
	it, err := item.Parse("Item Class: Wands\nRarity: Unique\nCursecarver\nAcrid Wand\n--------\n" +
		"{ Unique Modifier }\n40(34-44)% more Spell Damage\n{ Unique Modifier }\n15(10-20)% increased Cast Speed\n" +
		"{ Unique Modifier }\n40(30-50)% increased Mana Regeneration Rate\n{ Unique Modifier }\n+4 to Level of Despair Skills")
	if err != nil || len(it.Mods) != 4 {
		t.Fatal(it, err)
	}
	s := New(it)
	for i := range it.Mods {
		if s.Rows[i].Enabled != (i == 3) || s.Rows[i].Variant != (i == 3) {
			t.Fatal(s.Rows)
		}
	}
}

func TestTabletIDs(t *testing.T) {
	for _, tc := range []struct{ text, ids string }{
		{"Map contains 2 additional Essences", "explicit.stat_2162684861,explicit.stat_395808938"},
		{"На карте можно встретить дополнительных духов азмири: 2", "explicit.stat_358129101,explicit.stat_775597083"},
		{"10% increased Gold found in Map", "explicit.stat_1276056105"},
		{"10% reduced Experience gain", "explicit.stat_3666934677"},
		{"10% увеличение редкости находимых на карте предметов", "explicit.stat_2306002879"},
		{"10% увеличение урона от чар неподдерживаемыми умениями за каждые 100 максимума здоровья", ""},
		{"10% chance for Recouped Life or Mana to have 20% increased Recoup Speed", "explicit.stat_1356088065"},
	} {
		m := item.ParseMod(tc.text, item.Mod{Kind: "explicit"})
		if got := strings.Join(m.IDs, ","); got != tc.ids {
			t.Errorf("%s: got %q, want %q", tc.text, got, tc.ids)
		}
	}
}

func TestStatRulePayload(t *testing.T) {
	for _, tc := range []struct{ kind, text, id, bound string }{
		{"fractured", "12% reduced Cost Efficiency of Attacks", "3350279336", "-12"},
		{"fractured", "12% уменьшение эффективности расхода ресурсов атаками", "3350279336", "-12"},
		{"rune", "Intimidate Enemies on Block for 3 seconds", "3703496511", "3"},
		{"rune", "Устрашает врагов при блоке на 3 секунд(-ы)", "3703496511", "3"},
		{"explicit", "20% reduced Flask Charges used", "644456512", "20"},
		{"explicit", "20% increased Flask Charges used", "644456512", "-20"},
		{"explicit", "2.5 Life Regeneration per second", "3325883026", "2.5"},
		{"explicit", "Always Poison on Hit", "795138349", "100"},
		{"explicit", "50% шанс  отбросить истекающих кровью врагов при нанесении ударов", "2544310707", "50"},
		{"explicit", "12% reduced Physical Damage", "1509134228", "-12"},
		{"explicit", "12% уменьшение шанса появления алтарей", "689816330", "-12"},
		{"explicit", "12% reduced Pack Size in Map", "2017682521", "-12"},
		{"explicit", "Rare Monsters in your Maps have 2 additional Modifiers", "2550456553", "2"},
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

func TestGameWordingUsesConfirmedTradeIDs(t *testing.T) {
	for _, tc := range []struct{ text, id string }{
		{"Не может быть отравлен", "explicit.stat_3835551335"},
		{"Unaffected by Bleeding", "explicit.stat_3509044263"},
		{"35% increased Damage against Heavy Stunned enemies", "explicit.stat_2677352961"},
		{"35% увеличение урона по сильно оглушенным врагам", "explicit.stat_2677352961"},
	} {
		it, err := item.Parse("Item Class: Rings\nRarity: Rare\nAudit\nGold Ring\n--------\n{ Prefix Modifier }\n" + tc.text +
			"\n{ Suffix Modifier }\n7(7-9)% increased Strength and Dexterity")
		if err != nil || len(it.Mods) != 2 || len(it.Mods[1].IDs) != 0 {
			t.Fatal(tc.text, it.Mods, err)
		}
		s := New(it)
		s.Rows[0].Enabled = true
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), tc.id) || strings.Count(string(body), `"id":`) != 1 {
			t.Fatal(tc.text, string(body), err)
		}
	}
}

func TestCandidateActivation(t *testing.T) {
	const id = "explicit.stat_4248928173"
	defer item.SetTradeStats(nil)
	parse := func(text string) Search {
		it, err := item.Parse("Item Class: Rings\nRarity: Rare\nAudit\nGold Ring\n--------\n{ Suffix Modifier }\n" + text)
		if err != nil || len(it.Mods) != 1 || it.Mods[0].CandidateID != id {
			t.Fatal(it, err)
		}
		return New(it)
	}
	const en = "7(7-9)% increased Strength and Dexterity"
	item.SetTradeStats(map[string]int{"implicit.stat_4248928173": 1, "explicit.stat_538848803": 1, id: 2})
	before := parse(en)
	if !before.Rows[0].Pending || before.Rows[0].Available() {
		t.Fatal(before.Rows)
	}
	item.SetTradeStats(map[string]int{id: 1})
	for _, text := range []string{en, "7(7-9)% увеличение силы и ловкости"} {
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
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nLost Orb\nRuby Ring\n--------\nItem Level: 82\n--------\n+100(80-120) to maximum Life\n+14% increased Attack Speed\n+10 to Mystery\n--------\nCorrupted")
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
