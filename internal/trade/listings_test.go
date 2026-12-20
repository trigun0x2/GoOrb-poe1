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
