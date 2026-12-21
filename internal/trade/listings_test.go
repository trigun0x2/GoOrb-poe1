package trade

import (
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestListingModes(t *testing.T) {
	s := New(item.Item{Rarity: "Rare", Base: "Ruby Ring"})
	lots := []Listing{
		{base: "Ruby Ring", rarity: "Rare", Seller: "A", Online: true},
		{base: "Ruby Ring", rarity: "Rare", Seller: "B", Instant: true},
		{base: "Ruby Ring", rarity: "Rare", Seller: "C", Instant: true, Online: true},
		{base: "Ruby Ring", rarity: "Rare", Seller: "D"},
	}
	for _, tt := range []struct {
		mode            ListingMode
		status, sellers string
	}{
		{Online, "online", "AC"},
		{Instant, "securable", "BC"},
		{Available, "available", "ABC"},
		{"unknown", "online", "AC"},
	} {
		s.Mode = tt.mode
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), `"status":{"option":"`+tt.status+`"}`) {
			t.Fatal(tt, string(body), err)
		}
		link, err := s.URL("Standard")
		if err != nil || !strings.Contains(link, tt.status) {
			t.Fatal(tt, link, err)
		}
		var sellers string
		for _, lot := range s.Match(lots) {
			sellers += lot.Seller
		}
		if sellers != tt.sellers {
			t.Fatal(tt, sellers)
		}
	}
}

func TestImportedOffers(t *testing.T) {
	const result = `{"id":"one","item":{"league":"Standard","rarity":"Rare","ilvl":80,"baseType":"Ruby Ring","explicitMods":[{"description":"+94 to maximum Life","hash":"explicit.stat_3299347043"}]},"listing":{"indexed":"2026-12-19T13:02:05Z","price":{"amount":10,"currency":"chaos"},"account":{"name":"Fixture","online":{}}}}`
	second := strings.NewReplacer("one", "two", "+94", "+84", "Fixture", "Second", `"indexed":`, `"fee":1,"indexed":`).Replace(result)
	data := `{"result":[null,` + result + "," + second + "," + result + "," + strings.Replace(result, `"one"`, `"gone","gone":true`, 1) + "]}"
	rows, err := ParseListings(data, "Standard")
	if err != nil || len(rows) != 2 || rows[0].Seller != "Fixture" || rows[0].Amount != 10 || rows[0].Indexed.IsZero() {
		t.Fatal(rows, err)
	}
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nName\nRuby Ring\n--------\n+100(80-120) to maximum Life")
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	if got := s.Match(rows); len(got) != 0 {
		t.Fatal("Min accepted a lower roll", got)
	}
	s.SetBounds(BoundSuggested)
	if got := s.Match(rows); len(got) != 1 || got[0].Seller != "Fixture" {
		t.Fatal(got)
	}
	for i := range s.Rows {
		s.Rows[i].Enabled = false
	}
	if got := s.Match(rows); len(got) != 2 {
		t.Fatal(got)
	}
	s.Mode = Instant
	if got := s.Match(rows); len(got) != 1 || got[0].Seller != "Second" {
		t.Fatal(got)
	}
	s.SameBase = true
	s.Item.Base = "Gold Ring"
	if got := s.Match(rows); len(got) != 0 {
		t.Fatal(got)
	}
	for _, bad := range []string{"not JSON", "{}", "https://www.pathofexile.com/", data, strings.Repeat("x", 2<<20+1)} {
		if _, err := ParseListings(bad, "Hardcore"); err == nil {
			t.Error("wrong league or malformed import accepted")
		}
	}
}

func TestDirectionalDefaults(t *testing.T) {
	for _, tc := range []struct{ rarity, text, lo, hi string }{
		{"Rare", "+94(90-99) to maximum Life", "90", ""},
		{"Rare", "+94 to maximum Life", "94", ""},
		{"Rare", "20% increased Attribute Requirements", "", "20"},
		{"Rare", "20(15-25)% increased Attribute Requirements", "", "22"},
		{"Rare", "20(15-25)% reduced Attribute Requirements", "18", ""},
		{"Unique", "Gain 12(7-13)% of Damage as Extra Chaos Damage", "11", ""},
		{"Unique", "Gain 13(7-13)% of Damage as Extra Chaos Damage", "13", ""},
		{"Unique", "Gain 1 Rage on Melee Hit", "1", ""},
		{"Unique", "Gain 9% of Damage as Extra Cold Damage", "9", ""},
	} {
		m := item.ParseMod(tc.text, item.Mod{Kind: "explicit"})
		s := New(item.Item{Rarity: tc.rarity, Name: "Heart of the Well", Base: "Diamond", Mods: []item.Mod{m}})
		s.SetBounds(BoundSuggested)
		r := s.Rows[0]
		if !r.Numeric() || r.Min != tc.lo || r.Max != tc.hi {
			t.Errorf("%s got %q .. %q", tc.text, r.Min, r.Max)
		}
		if tc.rarity == "Unique" && !r.Variant {
			t.Error("missing variant")
		}
		if strings.Contains(tc.text, "reduced") {
			b, _ := r.bounds(item.English)
			if b["max"] != -18.0 {
				t.Fatal(b)
			}
		}
	}
}
func TestOnlineRoll(t *testing.T) {
	var l OfferDetails
	l.Price.Amount, l.Price.Currency, l.Account.Name = 2, "exalted", "A"
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nName\nRuby Ring\n--------\n+100 to maximum Life")
	if err != nil {
		t.Fatal(err)
	}
	r := New(it).Rows[0]
	const raw = `{"league":"Standard","explicitMods":["+94 to maximum Life"]}`
	x, ok := l.OnlineOffer([]byte(raw), "Standard")
	if v, found := x.Roll(r); !ok || !found || v != 94 {
		t.Fatal(x, ok, v, found)
	}
	if _, ok := l.OnlineOffer([]byte(raw), "Hardcore"); ok {
		t.Fatal("wrong league")
	}
	if x, ok := l.OnlineOffer([]byte(`{"league":"Standard","explicitMods":42}`), "Standard"); !ok || x.Amount != 2 {
		t.Fatal("lost price")
	}
}

func TestTrade2MixedDomains(t *testing.T) {
	var offer OfferDetails
	offer.Price.Amount, offer.Price.Currency, offer.Account.Name = 1, "divine", "Fixture"
	const raw = `{"baseType":"Infernal Crossbow","explicitMods":[
		{"description":"+3 to Level of all [Attack] Skills","domain":"crafted","hash":"stat.crafted.stat_3035140377"},
		{"description":"+140 to [Accuracy|Accuracy] Rating","domain":"desecrated","hash":"stat_691932474"},
		{"description":"+21 to [Dexterity]","hash":"stat.fractured.stat_3261801346"}
	]}`
	x, ok := offer.OnlineOffer([]byte(raw), "Standard")
	if !ok || !x.fractured || len(x.Details) != 3 {
		t.Fatal(x)
	}
	for i, tc := range []struct {
		kind, id string
		value    float64
	}{
		{"crafted", "3035140377", 3}, {"desecrated", "691932474", 140}, {"fractured", "3261801346", 21},
	} {
		v := x.values[tc.kind+".stat_"+tc.id]
		if x.Details[i].Kind != tc.kind || v == nil || *v != tc.value || x.values["explicit.stat_"+tc.id] != nil {
			t.Fatal(tc, x.Details, x.values)
		}
	}
}

func TestTrade2ModHashes(t *testing.T) {
	var offer OfferDetails
	offer.Price.Amount, offer.Price.Currency, offer.Account.Name = 450, "divine", "Fixture"
	const raw = `{"implicitMods":[{"description":"Has 2 [Charm] Slots","hash":"stat.implicit.stat_1416292992"}],
		"explicitMods":[
			{"description":"Legacy of [LegacyOfSilver|Silver]","hash":"stat.explicit.stat_264262054|11"},
			{"description":"Legacy of [LegacyOfSilver|Silver]","hash":"stat.explicit.stat_264262054|11"},
			{"description":"Legacy of [LegacyOfSulphur|Sulphur]","hash":"stat.explicit.stat_264262054|13"},
			{"description":"Legacy of [LegacyOfQuicksilver|Quicksilver]","hash":"stat.explicit.stat_264262054|8"},
			{"description":"All [MagesLegacy|Mage's Legacies] have 26% increased effect per duplicate [MagesLegacy|Mage's Legacy] you have","hash":"stat.explicit.stat_3874491706"},
			{"description":"+84 to maximum [Life]","hash":"stat.explicit.stat_999999"}
		]}`
	x, ok := offer.OnlineOffer([]byte(raw), "Standard")
	if !ok {
		t.Fatal("missing listing")
	}
	for id, want := range map[string]float64{
		"implicit.stat_1416292992": 2, "explicit.stat_3874491706": 26,
		legacyPrefix + "11": 2, legacyPrefix + "13": 1, legacyPrefix + "8": 1, duplicatesKey: 1,
	} {
		if got := x.values[id]; got == nil || *got != want {
			t.Errorf("%s: got %v, want %v", id, got, want)
		}
	}
	if x.values["explicit.stat_3299347043"] != nil {
		t.Fatal("accepted a conflicting hash")
	}
}

func TestCompareTradeMarkup(t *testing.T) {
	var offer OfferDetails
	offer.Price.Amount, offer.Price.Currency, offer.Account.Name = 3, "chaos", "Seller"
	const raw = `{"league":"Standard","baseType":"Ruby Ring","rarity":"Rare","ilvl":79,
		"extended":[],"properties":[{"name":"Quality","type":6,"values":[["+15%",1]]}],
		"implicitMods":["+21% to [Fire|Fire Resistance]"],
		"explicitMods":[{"description":"+87 to maximum [Life]","hash":"explicit.stat_3299347043"},
			{"description":"+19 to [Strength]","hash":"stat_4080418644"},
			"+32% to [Cold Resistance]",{"description":"+34% to [Lightning|Lightning Resistance]"}]}`
	x, ok := offer.OnlineOffer([]byte(raw), "Standard")
	if !ok {
		t.Fatal("missing offer")
	}
	want := map[string]float64{"ilvl": 79, "quality": 15, "implicit.stat_3372524247": 21,
		"explicit.stat_3299347043": 87, "explicit.stat_4080418644": 19,
		totalLife: 125, totalStrength: 19, totalElemental: 87}
	for id, v := range want {
		if got := x.values[id]; got == nil || *got != v {
			t.Errorf("%s: got %v, want %v", id, got, v)
		}
	}
	m := item.ParseMod("+100 к максимуму здоровья", item.Mod{Kind: "explicit"})
	s := New(item.Item{Rarity: "Rare", Base: "Ruby Ring", Language: item.Russian, Mods: []item.Mod{m}})
	if v, ok := x.Roll(s.Rows[0]); !ok || v != 87 {
		t.Fatalf("RU life vs EN listing: %v %v", v, ok)
	}
	if _, ok := offer.OnlineOffer([]byte(raw), "Hardcore"); ok {
		t.Fatal("wrong league")
	}
}

func TestListingDetailsKeepUnknownModifiers(t *testing.T) {
	var offer OfferDetails
	offer.Price.Amount, offer.Price.Currency, offer.Account.Name = 1, "divine", "Fixture"
	const raw = `{"name":"[Example|Test Blade]","baseType":"Holy Longsword","ilvl":78,"corrupted":true,
	"properties":[{"name":"Quality","values":[["+18%",1]]}],"explicitMods":[false,"Adds 20 to 35 [Physical Damage]","Novel [Skill|Effect] with 5 charges"],
	"craftedMods":42,"implicitMods":["+21% to [Fire Resistance]"]}`
	x, ok := offer.OnlineOffer([]byte(raw), "Standard")
	name, base := x.Title()
	if !ok || name != "Test Blade" || base != "Holy Longsword" || x.ItemLevel() != 78 || !x.Corrupted() || len(x.Details) != 4 {
		t.Fatal(x)
	}
	if x.Details[3].Text != "Novel Effect with 5 charges" || x.Details[1].Kind != "implicit" || *x.values["quality"] != 18 || *x.values["explicit.stat_1940865751"] != 27.5 {
		t.Fatal(x.Details, x.values)
	}
}
