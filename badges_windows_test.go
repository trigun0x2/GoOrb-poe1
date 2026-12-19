package main

import (
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"testing"
)

func TestTierRules(t *testing.T) {
	for _, tc := range []struct {
		class, kind string
		tier        int
		want        badge
	}{
		{"Rings", "explicit", 0, badge{}},
		{"Rings", "explicit", 1, badge{"Tier 1", tierGold, 0, tierGold}},
		{"Rings", "crafted", 2, badge{"Tier 2", dark, tierGold, tierGold}},
		{"Rings", "fractured", 3, badge{"Tier 3", lineColor, 0, lineColor}},
		{"Rings", "desecrated", 1, badge{"Tier 1", tierGold, 0, tierGold}},
		{"Jewels", "explicit", 1, badge{}},
		{"Jewels", "explicit", 2, badge{"Tier 2", lineColor, 0, 0}},
		{"Cluster Jewels", "crafted", 3, badge{"Tier 3", lineColor, 0, 0}},
		{"Memory Lines", "explicit", 1, badge{}},
		{"Rings", "implicit", 1, badge{}},
		{"Rings", "implicit", 4, badge{"Tier 4", lineColor, 0, 0}},
		{"Waystones", "explicit", 1, badge{}},
		{"Tablets", "crafted", 2, badge{}},
	} {
		it := item.Item{Class: tc.class, Mods: []item.Mod{{Kind: tc.kind, Tier: tc.tier, IDs: []string{"test"}}}}
		s := trade.New(it)
		if b := tierBadge(it, &s.Rows[0]); b != tc.want {
			t.Errorf("%+v: got %+v", tc, b)
		}
	}
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nName\nRuby Ring\n--------\n{ Prefix (Rank: 1) }\n+50 to maximum Life")
	if err != nil || len(it.Mods) != 1 || it.Mods[0].Rank != 1 || it.Mods[0].Tier != 0 {
		t.Fatal(it, err)
	}
}

func TestSwordBadges(t *testing.T) {
	it, err := item.Parse(swordRU)
	if err != nil {
		t.Fatal(err)
	}
	u := overlay{search: trade.New(it), box: rect{Bottom: 900}, dpi: 96}
	u.arrangeFilters()
	if len(u.lines) != 6 {
		t.Fatal(u.lines)
	}
	for i, tc := range []struct {
		source, tier string
		bg           uintptr
	}{
		{"", "", 0}, {"собственное", "", dark}, {"свойство", "Ур 3", dark}, {"Очернённый", "Ур 1", 0x22543d}, {"свойство", "Ур 3", dark}, {"мастер", "Ур 2", 0x3182ce},
	} {
		l := u.lines[i]
		if l.tag.label != tc.source || l.tier.label != tc.tier || l.tag.bg != tc.bg {
			t.Fatal(i, l, tc)
		}
	}
}
