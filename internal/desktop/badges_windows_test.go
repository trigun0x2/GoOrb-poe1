package desktop

import (
	"runtime"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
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
	it, err := item.Parse(swordRU(t))
	if err != nil {
		t.Fatal(err)
	}
	u := overlay{search: trade.New(it), showHidden: true, box: rect{Bottom: 1200}, canvas: canvas{dpi: 96}}
	u.arrangeFilters()
	if len(u.lines) < 8 {
		t.Fatal(u.lines)
	}
	for i, tc := range []struct {
		source, tier string
		bg           uintptr
	}{
		{"", "", 0}, {"", "", 0}, {"", "", 0}, {"собственное", "", dark}, {"", "Ур 3", 0}, {"Очерн.", "Ур 1", 0x22543d}, {"", "Ур 3", 0}, {"мастер", "Ур 2", 0x3182ce},
	} {
		l := u.lines[i]
		if l.tag.label != tc.source || l.tier.label != tc.tier || l.tag.bg != tc.bg {
			t.Fatal(i, l, tc)
		}
	}
}

func TestSourceBadgeClick(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dc, _, _ := getDC.Call(0)
	defer releaseDC.Call(0, dc)
	var a application
	u := &a.ui
	defer u.release()
	it := item.Item{Class: "Crossbows", Base: "Infernal Crossbow", Rarity: "Rare"}
	for _, dpi := range []int{96, 144, 192} {
		u.prepare(dpi, 1200)
		if !u.buffer(dc) {
			t.Fatal("no buffer")
		}
		u.box = rect{Bottom: 1200}
		for _, lang := range []item.Language{item.English, item.Russian} {
			it.Language = lang
			for _, kind := range []string{"crafted", "desecrated", "implicit", "fractured", "rune", "enchant"} {
				it.Mods = []item.Mod{it.ParseMod("+10 to maximum Life", item.Mod{Kind: kind, Tier: 1})}
				u.search = trade.New(it)
				u.showHidden = true
				u.arrangeFilters()
				l := &u.lines[0]
				u.drawRow(l)
				b := l.sourceBox
				if b == (rect{}) || l.tier.label != "" && int(b.Top) < l.top+rowHeight/2 {
					t.Fatal("missing or overlapping badge", b)
				}
				r := &u.search.Rows[l.index]
				r.Enabled = false
				a.prices.link = "old"
				x, y := int(b.Left)+1, int(b.Top)+7
				a.clickFilter(x, y, false)
				if !r.Enabled || r.FilterSource() != kind || a.prices.link != "" {
					t.Fatal(dpi, r)
				}
				u.drawRow(&u.lines[0])
				if l.sourceBox != b {
					t.Fatal(dpi, lang, kind, b, l.sourceBox)
				}
				a.clickFilter(x, y, false)
				if r.FilterSource() != "any" || !r.Enabled {
					t.Fatal(dpi, r)
				}
			}
		}
	}
}
