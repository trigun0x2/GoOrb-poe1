package trade

import (
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestCraftBaseAffixes(t *testing.T) {
	it, err := item.Parse(`Item Class: Rings
Rarity: Rare
Ember Loop
Ruby Ring
--------
Item Level: 87
--------
{ Prefix Modifier "Hybrid" (Tier: 4) }
+30 to maximum Life
+14 to maximum Mana
{ Suffix Modifier "Cold" (Tier: 4) }
+20% to Cold Resistance`)
	if err != nil || it.Prefixes != 1 || it.Suffixes != 1 {
		t.Fatal(it, err)
	}
	s := New(it)
	if !s.CanCraftBase() {
		t.Fatal("missing crafting preset")
	}
	for _, r := range s.Rows {
		if r.Kind == "affix" && (r.Enabled || !r.Secondary()) {
			t.Fatal(r)
		}
	}
	base := s.BaseSearch()
	body, err := base.Payload()
	if err != nil || !base.SameBase || !base.CraftBase || base.LevelRow().Min != "86" || !strings.Contains(string(body), emptyAffix+`","value":{"min":4}`) || strings.Contains(string(body), totalLife) {
		t.Fatal(string(body), err)
	}
	for _, tc := range []struct {
		p, q int
		want string
	}{{3, 2, emptySuffix}, {2, 3, emptyPrefix}, {3, 3, ""}, {0, 0, ""}} {
		it.Prefixes, it.Suffixes = tc.p, tc.q
		base = New(it).BaseSearch()
		var got string
		for _, r := range base.Rows {
			if r.Kind == "affix" && r.Enabled {
				got = r.ColumnKey()
			}
		}
		if got != tc.want {
			t.Fatal(tc, got)
		}
	}
	it.Corrupted = true
	if New(it).CanCraftBase() {
		t.Fatal("corrupted crafting base")
	}
}

func TestPropertyVisibility(t *testing.T) {
	it := item.Item{Base: "Jade Amulet", Class: "Amulets", Rarity: "Unique", Name: "Choir of the Storm"}
	for _, tc := range []struct {
		kind, text string
		hidden     bool
	}{
		{"enchant", "Allocates Executioner", true},
		{"enchant", "Allocates Charisma", false},
		{"implicit", "+10 to Dexterity", true},
		{"implicit", "+10(10-15) to Dexterity", false},
	} {
		it.Mods = []item.Mod{it.ParseMod(tc.text, item.Mod{Kind: tc.kind})}
		r := New(it).Rows[0]
		if !r.Available() || r.Secondary() != tc.hidden || r.Enabled && tc.hidden {
			t.Fatal(tc, r)
		}
	}
	it.Class, it.Base = "Jewels", "Cobalt Jewel"
	it.Mods = []item.Mod{it.ParseMod("+10 to Dexterity", item.Mod{Kind: "implicit"})}
	if New(it).Rows[0].Secondary() {
		t.Fatal("jewel implicit hidden")
	}
}

func TestEquipmentCoverage(t *testing.T) {
	it := item.Item{Class: "Helmets", Base: "Test Helmet", Rarity: "Rare", Armour: 400, Evasion: 120}
	it.Mods = []item.Mod{it.ParseMod("+50(48-55) to Armour", item.Mod{Kind: "explicit"})}
	s := New(it)
	key := strings.Join(it.Mods[0].IDs, ",")
	mod := sampleRoll(t, s, key, 50)
	if !sampleRoll(t, s, "ar", 480).Enabled || !sampleRoll(t, s, "ev", 144).Enabled || mod.HiddenBy != IncludedInDefence || mod.Enabled {
		t.Fatal(s.Rows)
	}
	it.Armour = 0
	if sampleRoll(t, New(it), key, 50).Secondary() {
		t.Fatal("hidden without a matching total")
	}
	it.Rarity = "Normal"
	it.Level = 86
	it.Mods = []item.Mod{item.ParseMod("+10 to Dexterity", item.Mod{Kind: "implicit"})}
	s = New(it)
	if !s.SameBase || !s.LevelRow().Enabled || !sampleRoll(t, s, strings.Join(it.Mods[0].IDs, ","), 10).Enabled {
		t.Fatal(s)
	}
}

func TestFracturedBaseSearch(t *testing.T) {
	it := item.Item{Class: "Body Armours", Base: "Astral Plate", Rarity: "Rare", Level: 86, Quality: 20, Fractured: true, Prefixes: 1, Suffixes: 1,
		Mods: []item.Mod{
			item.ParseMod("+118(115-129) to maximum Life", item.Mod{Kind: "fractured", Affix: "Prefix", Tier: 1}),
			item.ParseMod("+45(42-45)% to Fire Resistance", item.Mod{Kind: "explicit", Affix: "Suffix", Tier: 1}),
		}}
	s := New(it)
	if !s.CanCraftBase() {
		t.Fatal("quality hides the base search")
	}
	raw, err := s.BaseSearch().Payload()
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, want := range []string{`"type":"Astral Plate"`, `"fractured_item":{"option":"true"}`, `"ilvl":{"min":86}`, `{"filters":[{"id":"fractured.stat_3299347043","value":{"min":118}}],"type":"and"}`} {
		if !strings.Contains(body, want) {
			t.Fatal(want, body)
		}
	}
	for _, unwanted := range []string{"explicit.", "crafted.", "empty", "count"} {
		if strings.Contains(body, unwanted) {
			t.Fatal(unwanted, body)
		}
	}
	it.Fractured, it.Mods = false, it.Mods[1:]
	if New(it).CanCraftBase() {
		t.Fatal("offered a finished item as a base")
	}
}
