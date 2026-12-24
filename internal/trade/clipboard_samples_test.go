package trade

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func clipboardSample(t *testing.T, name string) Search {
	t.Helper()
	data, err := os.ReadFile("../item/testdata/" + name + ".txt")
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

func TestAffixGroups(t *testing.T) {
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
	x := Listing{Online: true, base: "Gold Ring", rarity: "Rare"}
	x.Currency = "divine"
	y := x
	y.Currency = "exalted"
	if got := s.Match([]Listing{y, x}); len(got) != 1 || got[0].Currency != "divine" {
		t.Error(got)
	}
}
