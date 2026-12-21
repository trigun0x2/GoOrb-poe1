package desktop

import (
	"strings"
	"testing"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestComparisonLayout(t *testing.T) {
	for _, dpi := range []int{96, 120, 144, 192} {
		for _, x := range []int32{-1900, -50} {
			area := rect{Left: -1920, Right: 0, Bottom: 960}
			u := overlay{canvas: canvas{dpi: dpi}, compared: &trade.Listing{}, compareLines: make([]trade.ListingLine, 80)}
			w := int32(u.px(width))
			left := panelX(area, point{x: x}, w)
			u.box = rect{Left: left, Right: left + w, Bottom: area.Bottom}
			for _, lines := range []int{0, 3, 14} {
				u.attachSide(area, point{x: x}, lines)
				b := u.windowBox()
				if b.Left < area.Left || b.Right > area.Right || u.mainBox(b) != u.box || u.compareSide.Top < 0 || u.compareSide.Bottom-u.compareSide.Top < int32(u.px(compareMinHeight))-1 {
					t.Fatal("comparison clipped", dpi, b, u.compareSide)
				}
				if lines > 0 && (u.compareSide.Bottom != u.limitSide.Top || u.compareSide.Left != u.limitSide.Left) || lines == 0 && u.compareSide.Bottom != area.Bottom {
					t.Fatal("bad stacking", dpi, u.compareSide, u.limitSide)
				}
			}
		}
	}
}

func checkListingComparison(t *testing.T) {
	t.Helper()
	var offer trade.OfferDetails
	offer.Price.Amount, offer.Price.Currency, offer.Account.Name = 2, "divine", "Fixture"
	lot, ok := offer.OnlineOffer([]byte(`{"name":"Frost Knot","baseType":"Ruby Ring","rarity":"Rare","ilvl":79,"properties":[{"name":"Quality","type":6,"values":[["+15%",1]]}],"implicitMods":["+21% to [Fire|Fire Resistance]"],"explicitMods":[{"description":"+87 to maximum [Life]","hash":"explicit.stat_3299347043"},{"description":"+19 to [Strength]","hash":"stat_4080418644"},"+32% to [Cold Resistance]","+34% to [Lightning|Lightning Resistance]","+57 to maximum [Mana]","Gain 12% of [Damage] as Extra [Chaos Damage] against enemies affected by [Poison]"]}`), "Standard")
	if !ok {
		t.Fatal("missing comparison fixture")
	}
	second := lot
	second.Seller = "Second"
	second.Details = make([]trade.ListingLine, 80)
	for i := range second.Details {
		second.Details[i] = trade.ListingLine{Kind: "explicit", Text: "Another roll"}
	}
	u := &app.ui
	for _, limits := range []bool{false, true} {
		app.leagues.ShowRateLimit = limits
		app.present(item.Example)
		app.prices.link = "filtered"
		app.setHits([]trade.Listing{lot, second})
		start := foreground()
		click := func(row int) {
			y := u.tradeTop() + barHeight + 35 + row*listingHeight
			sendMessage.Call(app.hwnd, 0x201, 0, uintptr(u.mainInset()+u.px(405))|uintptr(u.px(y))<<16)
			updateWindow.Call(app.hwnd)
		}
		click(0)
		card := u.compareSide
		b := u.windowBox()
		var actual rect
		getWindowRect.Call(app.hwnd, uintptr(unsafe.Pointer(&actual)))
		if u.compared == nil || u.compared.Seller != "Fixture" || card == (rect{}) || b != actual || (u.limitSide != (rect{})) != limits || len(app.pins) != 0 {
			t.Fatal("comparison did not attach", u.compared, card, b, actual, u.limitSide)
		}
		if app.outsideClick(0x201, point{b.Left + card.Left + 10, b.Top + card.Top + 10}) || app.prices.link != "filtered" || app.cancelOffers != nil || start != foreground() {
			t.Fatal("card changed focus or requested prices")
		}
		var text []string
		for _, line := range u.compareLines {
			text = append(text, line.Text)
		}
		if shown := strings.Join(text, " "); !strings.Contains(shown, "+87 to maximum Life") || !strings.Contains(shown, "enemies affected by Poison") {
			t.Fatal("missing seller mods", shown)
		}
		box := uintptr(u.mainInset()+u.px(margin+12)) | uintptr(u.px(u.lines[0].top+25))<<16
		sendMessage.Call(app.hwnd, 0x200, 0, box)
		sendMessage.Call(app.hwnd, 0x204, 2, box)
		updateWindow.Call(app.hwnd)
		if u.column != &u.search.Rows[u.lines[0].index] || u.hoverColumn != u.column || u.compared == nil || app.prices.link != "filtered" {
			t.Fatal("checkbox right-click with attached card")
		}
		click(1)
		if u.compared == nil || u.compared.Seller != "Second" {
			t.Fatal("switch listing")
		}
		sendMessage.Call(app.hwnd, 0x204, 2, box)
		if u.column != nil || u.compared == nil {
			t.Fatal("repeat right-click should clear only the column")
		}
		r := u.compareSide
		sendMessage.Call(app.hwnd, 0x200, 0, uintptr(r.Left+20)|uintptr(r.Top+60)<<16)
		app.scroll(-120)
		if u.compareOffset != 1 || app.prices.scroll != 0 || u.limitOffset != 0 || app.prices.hover {
			t.Fatal("card scroll leaked")
		}
		// Exercise the real HWND without sending any keystrokes to the game.
		visible := user.NewProc("IsWindowVisible")
		owner, gen, panel, selected := foreground(), app.generation, u.box, u.compared
		app.setAltHidden(true)
		app.setAltHidden(true)
		if shown, _, _ := visible.Call(app.hwnd); shown != 0 || !u.visible || app.outsideClick(0x201, point{panel.Right + 1, panel.Bottom + 1}) {
			t.Fatal("inspection must hide the panel without dismissing it")
		}
		app.setAltHidden(false)
		if shown, _, _ := visible.Call(app.hwnd); shown == 0 || app.generation != gen || foreground() != owner ||
			u.box != panel || u.compared != selected || u.compareOffset != 1 || u.compareSide != r ||
			(u.limitSide != (rect{})) != limits || app.prices.link != "filtered" || len(app.prices.hits) != 2 {
			t.Fatal("inspection changed the check, layout or focus")
		}
		sendMessage.Call(app.hwnd, 0x201, 0, uintptr(r.Right-12)|uintptr(r.Top+12)<<16)
		if !u.visible || u.compared != nil || u.compareSide != (rect{}) || (u.limitSide != (rect{})) != limits {
			t.Fatal("close card", u.limitSide, u.compareSide)
		}
		click(0)
		click(0)
		if u.compared != nil || !u.visible {
			t.Fatal("repeat click should close comparison")
		}
		click(0)
		app.clearOffers()
		if u.compared != nil || u.compareSide != (rect{}) {
			t.Fatal("stale comparison")
		}
		app.setAltHidden(true)
		app.hide()
		app.setAltHidden(false)
		if shown, _, _ := visible.Call(app.hwnd); shown != 0 || u.visible || u.altHidden {
			t.Fatal("Alt release reopened a dismissed check")
		}
	}
}
