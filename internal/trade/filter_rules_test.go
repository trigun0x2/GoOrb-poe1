package trade

import (
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestWaystoneComponentVisibility(t *testing.T) {
	it := item.Item{Class: "Waystones", Base: "Waystone (Tier 15)", MapTier: 15, Rarity: "Rare"}
	it.Mods = []item.Mod{item.ParseMod("10% chance for Recouped Life or Mana to have 20% increased Recoup Speed", item.Mod{Kind: "explicit"})}
	parts := 0
	for _, r := range New(it).Rows {
		if r.Local() {
			parts++
			if r.Enabled || r.HiddenBy != MapModifier {
				t.Error(r)
			}
		}
	}
	if parts != 2 {
		t.Fatal(parts)
	}
}

func TestBaseRecommendationsKeepOriginal(t *testing.T) {
	for _, rarity := range []string{"Normal", "Rare", "Magic"} {
		it := item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: rarity, Level: 85}
		it.Mods = []item.Mod{it.ParseMod("+25(20-30)% to Fire Resistance", item.Mod{Kind: "implicit"})}
		s := New(it)
		if rarity != "Normal" {
			s = s.BaseSearch()
		}
		for _, tc := range []struct {
			mode      BoundMode
			low, high string
		}{{BoundMin, "82", ""}, {BoundExact, "85", "85"}, {BoundMax, "", "85"}, {BoundSuggested, "82", ""}} {
			s.SetBounds(tc.mode)
			r := s.LevelRow()
			if r == nil || r.Original() != 85 || r.Min != tc.low || r.Max != tc.high || s.Tolerance() != 2 {
				t.Errorf("%s mode=%v tolerance=%d row=%+v", rarity, tc.mode, s.Tolerance(), r)
			}
			b, err := s.Payload()
			if err != nil || !strings.Contains(string(b), "fractured_item") {
				t.Errorf("%v %s", err, b)
			}
		}
	}
}

func TestCancelledTotalKeepsSources(t *testing.T) {
	it := item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Rare"}
	it.Mods = []item.Mod{it.ParseMod("+10% to Fire Resistance", item.Mod{Kind: "implicit"}), it.ParseMod("-10% to Fire Resistance", item.Mod{Kind: "explicit"})}
	for _, r := range New(it).Rows {
		if r.Secondary() || !r.Available() || r.Enabled {
			t.Error(r)
		}
	}
}

func TestListingAffixCounts(t *testing.T) {
	s := New(item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Rare", Level: 82, Prefixes: 3, Suffixes: 2}).BaseSearch()
	for _, tc := range []struct {
		extended string
		ok       bool
	}{
		{`{"mods":{"explicit":[{"tier":"P1"},{"tier":"P3"},{"tier":"P2"},{"tier":"S1"}],"crafted":[{"tier":"S2"}]}}`, true},
		{`{"mods":{"explicit":[{"tier":"P1"},{"tier":""}]}}`, false},
		{`{}`, false},
	} {
		x := Listing{Online: true}
		x.setItem(offerItem{BaseType: "Ruby Ring", Rarity: "Rare", Ilvl: 82, Extended: []byte(tc.extended)})
		for _, r := range s.Rows {
			if r.ColumnKey() == emptySuffix {
				v, ok := x.Roll(r)
				if ok != tc.ok || ok && v != 1 {
					t.Error(tc, v, ok)
				}
			}
		}
		if (len(s.Match([]Listing{x})) == 1) != tc.ok {
			t.Error(tc)
		}
	}
}
