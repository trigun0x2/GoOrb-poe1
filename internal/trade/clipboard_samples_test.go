package trade

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func clipboardSample(t *testing.T, name string) Search {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	it, err := item.Parse(string(data))
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	before, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	copySearch := s
	copySearch.Rows = append([]Row(nil), s.Rows...)
	for i := range copySearch.Rows {
		copySearch.Rows[i].HiddenBy = FixedUnique
	}
	if after, err := copySearch.Payload(); err != nil || string(after) != string(before) {
		t.Fatal("visibility changed payload", err)
	}
	return s
}

func sampleRoll(t *testing.T, s Search, key string, want float64) Row {
	t.Helper()
	for _, r := range s.Rows {
		if r.ColumnKey() == key {
			if r.Original() != want {
				t.Errorf("%s = %v, want %v", key, r.Original(), want)
			}
			return r
		}
	}
	t.Fatalf("missing %s on %s", key, s.Item.Base)
	return Row{}
}

func TestNormalClipboardBases(t *testing.T) {
	for _, tc := range []struct {
		name           string
		level, sockets float64
		min, exact     string
	}{
		{"voltaic-staff", 86, 3, "81", "86"}, {"flanged-mace", 83, 2, "82", "83"}, {"runeforged-plate", 83, 4, "82", "83"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := clipboardSample(t, tc.name)
			level := sampleRoll(t, s, "ilvl", tc.level)
			if !level.Enabled || level.Min != tc.min || !sampleRoll(t, s, "rune_sockets", tc.sockets).Enabled {
				t.Error(level)
			}
			s.SetBounds(BoundExact)
			if r := s.LevelRow(); r.Min != tc.exact || r.Max != tc.exact {
				t.Error(r)
			}
			switch tc.name {
			case "runeforged-plate":
				if !s.Item.TwiceCorrupted || s.Item.Ward != 283 || s.Item.Armour != 392 {
					t.Error(s.Item)
				}
				if r := sampleRoll(t, s, "enchant.stat_3299347043", 35); r.Enabled {
					t.Error(r)
				}
			case "voltaic-staff":
				for _, r := range s.Rows {
					if r.Kind == "skill" && r.Original() == 20 && r.Enabled {
						return
					}
				}
				t.Error("missing Lightning Bolt")
			}
		})
	}
}

func TestRareClipboardAffixes(t *testing.T) {
	s := clipboardSample(t, "vengeance-nail")
	if s.Item.Prefixes != 3 || s.Item.Suffixes != 2 || !s.Item.Fractured || !s.CanCraftBase() {
		t.Fatal(s.Item)
	}
	sampleRoll(t, s, totalElemental, 70)
	sampleRoll(t, s, totalCold, 38)
	sampleRoll(t, s, totalAllRes, 16)
	if !sampleRoll(t, s.BaseSearch(), emptySuffix, 1).Enabled {
		t.Error("empty suffix not selected")
	}
	s = clipboardSample(t, "chimeric-core")
	if s.Item.Prefixes != 3 || s.Item.Suffixes != 3 || !s.Item.Fractured {
		t.Fatal(s.Item)
	}
	sampleRoll(t, s, "dps", 606.83)
	sampleRoll(t, s, "edps", 506.05)
	if sampleRoll(t, s, "pdps", 100.78).HiddenBy != MinorContribution {
		t.Error("physical contribution")
	}
	kinds := map[string]bool{}
	fire := 0
	for _, r := range s.Rows {
		if r.Kind == "affix" {
			t.Error("unexpected empty slot")
		}
		if strings.HasPrefix(r.Label, "Adds ") && r.HiddenBy == IncludedInDPS {
			fire++
		}
		if r.FilterSource() == "any" {
			kinds[r.Kind] = true
		}
	}
	if fire != 2 || !kinds["desecrated"] || !kinds["fractured"] || !kinds["crafted"] {
		t.Error(fire, kinds)
	}
}

func TestTrade2AffixGroups(t *testing.T) {
	var it offerItem
	err := json.Unmarshal([]byte(`{"explicitMods":[
 {"hash":"explicit.stat_1","mods":[{"name":"of Kindling","tier":"S2"}]},
 {"hash":"explicit.stat_2","mods":[{"name":"of Kindling","tier":"S2"}]},
 {"hash":"explicit.stat_3","mods":[{"name":"Carbonising","tier":"P1"},{"name":"Carbonising","tier":"P1"}]}
 ]}`), &it)
	if err != nil {
		t.Fatal(err)
	}
	it.BaseType, it.Rarity = "Ruby Ring", "Rare"
	var x Listing
	x.setItem(it)
	if len(listingAffixes(&it, nil)) != 3 || x.values[emptySuffix] == nil || *x.values[emptySuffix] != 2 || x.values[emptyPrefix] == nil || *x.values[emptyPrefix] != 1 {
		t.Error(x.values)
	}
	it.ExplicitMods = append(it.ExplicitMods, modLine{Description: "unknown"})
	if listingAffixes(&it, nil) != nil {
		t.Error("incomplete data should not yield slot counts")
	}
}

func TestMatchPriceCurrency(t *testing.T) {
	s := New(item.Item{Class: "Rings", Base: "Gold Ring", Rarity: "Rare"})
	s.PriceCurrency = "divine"
	x := componentLot()
	x.Currency = "divine"
	y := x
	y.Currency = "exalted"
	if got := s.Match([]Listing{y, x}); len(got) != 1 || got[0].Currency != "divine" {
		t.Error(got)
	}
}
