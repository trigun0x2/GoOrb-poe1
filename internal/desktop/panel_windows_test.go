package desktop

import (
	"net/url"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const heartOfTheWell = `Item Class: Jewels
Rarity: Unique
Heart of the Well
Diamond
--------
Gain 12(7-13)% of Damage as Extra Chaos Damage
Gain 9(7-13)% of Damage as Extra Cold Damage
Gain 1 Rage on Melee Hit
+1% to Maximum Cold Resistance`

func TestWaystoneSection(t *testing.T) {
	it, err := item.Parse("Item Class: Waystones\nRarity: Rare\nBlood Progression\nWaystone (Tier 15)\n--------\nMonster Level: 79\nRevives Available: 0\nPack Size: +6%\n--------\n{ Prefix Modifier }\n23(20-25)% more Monster Life")
	if err != nil {
		t.Fatal(err)
	}
	a := application{ui: overlay{search: trade.New(it), visible: true, canvas: canvas{dpi: 96}, box: rect{Right: width, Bottom: 960}}}
	u := &a.ui
	u.arrangeFilters()
	y := header + rowHeight + 16
	if len(u.lines) != 2 || u.lines[0].index != 0 || u.lineAt(y).index != waystoneHeader {
		t.Fatal(u.lines)
	}
	top := u.tradeTop()
	a.click(100, y)
	if !u.showWaystone || u.tradeTop() != top+rowHeight || u.lines[2].index != 1 {
		t.Fatal(u.lines)
	}
	u.search.Rows[1].Enabled = true
	u.search.Rows[1].Min = "5"
	before, err := u.search.Payload()
	if err != nil || !strings.Contains(string(before), "map_packsize") {
		t.Fatal(err, string(before))
	}
	a.prices.hits = make([]trade.Listing, 10)
	a.prices.scroll = max(0, len(a.prices.hits)-a.listingRows())
	a.click(100, y)
	after, err := u.search.Payload()
	if err != nil || string(before) != string(after) || u.tradeTop() != top || len(a.prices.hits) != 10 || a.prices.scroll != max(0, 10-a.listingRows()) {
		t.Fatal(err, string(after))
	}
	a.click(100, y)
	if u.search.Rows[1].Min != "5" || !u.search.Rows[1].Enabled {
		t.Fatal("lost filter")
	}
}

func TestOffersUnderStationaryCursor(t *testing.T) {
	var a application
	u := &a.ui
	u.visible, u.dpi = true, 96
	u.box = rect{Bottom: 960, Right: width}
	u.search = trade.New(item.Item{Base: "Infernal Crossbow"})
	u.arrangeFilters()
	y := u.tradeTop() + barHeight + 37
	a.prices.moved = true
	a.priceHover(100, y)
	if a.listingRow(y) != 0 {
		t.Fatal("empty row is clickable")
	}
	a.setHits([]trade.Listing{{Currency: "chaos", Amount: 4}, {Currency: "chaos", Amount: 10}, {Currency: "chaos", Amount: 10}, {Currency: "divine", Amount: 1}})
	if a.prices.hoverRow != 1 || a.listingRow(y) != 1 {
		t.Fatal("first listing not highlighted")
	}
	a.clearOffers()
	if len(a.prices.hits) != 0 {
		t.Fatal("stale listings")
	}
}

func TestListingRowAfterScroll(t *testing.T) {
	a := application{}
	a.ui.dpi = 96
	a.ui.box.Bottom = 900
	a.prices.hits = make([]trade.Listing, 4)
	a.prices.scroll = 2
	first := a.ui.tradeTop() + barHeight + 27
	for y, want := range map[int]int{
		first - 1: 0, first: 1, first + listingHeight - 1: 1,
		first + listingHeight: 2, first + 2*listingHeight: 0,
	} {
		if got := a.listingRow(y); got != want {
			t.Errorf("listingRow(%d) = %d, want %d", y, got, want)
		}
	}
}

func TestUnmappedFilterIsVisibleAndReadOnly(t *testing.T) {
	if b := sourceBadge(item.Item{}, &trade.Row{}); b.label != "No Trade ID" || b.fg != dim {
		t.Fatal(b)
	}
	it, err := item.Parse(heartOfTheWell + "\n{ Unique Modifier }\n7(7-9)% increased Strength and Dexterity")
	if err != nil {
		t.Fatal(err)
	}
	a := application{}
	u := &a.ui
	u.search = trade.New(it)
	u.box = rect{Bottom: 900, Right: width}
	u.dpi = 96
	u.arrangeFilters()
	if len(u.lines) != 5 || u.showHidden {
		t.Fatal(u.lines)
	}
	l := u.lines[4]
	r := &u.search.Rows[l.index]
	if r.Available() || r.Enabled || l.slider || l.fields || l.tag.fg != dim || l.tag.label != "unconfirmed" || r.Label != "7% increased Strength and Dexterity" {
		t.Fatal(l, r)
	}
	a.prices.link = "cached"
	a.clickFilter(margin+7, l.top+20, false)
	a.clickFilter(margin+7, l.top+20, true)
	if r.Enabled || u.column != nil || a.prices.link != "cached" {
		t.Fatal("unmapped row changed search")
	}
	u.search.Rows[0].Enabled = true
	u.search.SetBounds(trade.BoundExact)
	body, err := u.search.Payload()
	if err != nil || !strings.Contains(string(body), "explicit.stat_3398787959") || strings.Contains(string(body), "Dexterity") {
		t.Fatal(string(body), err)
	}
}

func TestTradeButtonAndFilters(t *testing.T) {
	it, err := item.Parse(heartOfTheWell)
	if err != nil {
		t.Fatal(err)
	}
	u := overlay{search: trade.New(it), canvas: canvas{dpi: 96}, box: rect{Bottom: 900, Right: width}}
	u.search.SetBounds(trade.BoundSuggested)
	u.arrangeFilters()
	if len(u.search.Rows) != 4 || len(u.lines) != 4 || u.tradeTop() != header+4*rowHeight+controlsHeight {
		t.Fatal(u.search.Rows)
	}
	first := &u.search.Rows[0]
	scale := scaleFor(*first)
	if !first.Variant || first.Min != "11" || first.Max != "" || scale.low != 7 || scale.high != 13 || scale.pixel(12) <= sliderCenter {
		t.Fatal(first, scale)
	}
	drag := newDrag(first, scale.pixel(11), header)
	drag.move(scale.pixel(12) + 4)
	if first.Min != "12" || first.Max != "" {
		t.Fatal("slider did not snap to actual roll", first)
	}
	u.collapsed = true
	u.arrangeFilters()
	if u.tradeTop() != header+controlsHeight {
		t.Fatal("collapsed modifiers take up space")
	}
	u.collapsed = false
	for _, rows := range []int{1, 3, 4, 12} {
		u.box.Bottom = int32(header + footer + rows*rowHeight)
		u.arrangeFilters()
		y := header + min(4, rows)*rowHeight + controlsHeight
		if !u.tradeHit(tradeLeft+1, y+10) || u.tradeHit(tradeLeft-1, y+10) || u.tradeHit(width/2, y+10) || u.tradeHit(tradeLeft, y+barHeight) {
			t.Fatal(rows)
		}
	}
	u.search.SetBounds(trade.BoundExact)
	for i, id := range []string{"3398787959", "2505884597", "2709367754", "3676141501"} {
		r := &u.search.Rows[i]
		if !r.Numeric() || r.Enabled {
			t.Fatal(i, r)
		}
		r.Enabled = true
		link, err := u.search.URL("Conquerors of Wraeclast")
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		q := parsed.Query().Get("q")
		if !strings.Contains(q, `"id":"explicit.stat_`+id+`"`) || !strings.Contains(q, `"name":"Heart of the Well"`) || strings.Count(q, `"id":`) != 1 || !strings.Contains(q, `"min":`+r.Min) || !strings.Contains(q, `"max":`+r.Max) {
			t.Fatal(i, q)
		}
		r.Enabled = false
	}
}

func TestCompactFilterControls(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd, _, e := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(e)
	}
	defer destroyWindow.Call(hwnd)
	it, err := item.Parse(swordRU(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, dpi := range []int{96, 120, 144, 192} {
		a := application{hwnd: hwnd}
		u := &a.ui
		u.visible = true
		u.search = trade.New(it)
		u.dpi = dpi
		track := u.area(sliderLeft, sliderY-10, sliderRight-sliderLeft, 20)
		maxInput := u.area(fieldMax, fieldY, fieldWidth, fieldHeight)
		if track.Right > maxInput.Right || track.Top < maxInput.Bottom || track.Left < int32(u.px(fieldMin)) || track.Bottom >= int32(u.px(rowHeight)) {
			t.Fatal("incorrect slider layout", dpi, track, maxInput)
		}
		u.box = rect{Bottom: int32(u.px(1100)), Right: int32(u.px(width))}
		u.arrangeFilters()
		if len(u.lines) != 6 || !u.extra || !u.lines[0].slider || u.lines[3].fields || !u.lines[4].slider || !u.lines[4].fields || u.lines[4].index != 5 {
			t.Fatalf("bad default layout %+v", u.lines)
		}
		if u.search.Rows[3].Min != "100" || u.search.Rows[3].Max != "100" {
			t.Fatal("fixed modifier was widened")
		}
		for _, l := range u.lines {
			if u.lineAt(l.top).index != l.index || u.lineAt(l.top+l.height-1).index != l.index {
				t.Fatal("hit region", l)
			}
		}
		a.prices.link = "cached"
		toggle := func(x int) { a.click(u.px(x), u.px(u.controlsTop()+12)) }
		toggle(collapseEnd + 20)
		if !u.showHidden || len(u.lines) != len(u.search.Rows) || a.prices.link != "cached" {
			t.Fatal("hidden toggle changed search")
		}
		toggle(modsLeft + 20)
		if !u.showMods || !u.lines[0].slider || u.lines[3].slider || u.lines[4].tier.label != "Ур 3" || !strings.Contains(u.search.Rows[4].SourceText, "28(21-32)") {
			t.Fatal(u.lines)
		}
		toggle(margin + 10)
		if !u.collapsed || len(u.lines) != 0 || a.prices.link != "cached" {
			t.Fatal("collapse changed filters")
		}
		toggle(margin + 10)
		a.click(u.px(margin+6), u.px(u.lines[4].top+14))
		if !u.search.Rows[4].Enabled || a.prices.link != "" {
			t.Fatal("incorrect row toggled")
		}
		toggle(collapseEnd + 20)
		if u.lines[4].index != 4 {
			t.Fatal("active secondary filter became invisible")
		}
		u.search.SetBounds(trade.BoundExact)
		l := u.lines[4]
		a.prices.link = "cached"
		a.click(u.px(thresholdLeft+3), u.px(l.top+14))
		if !l.slider || l.height != rowHeight || a.prices.link != "cached" {
			t.Fatal("click in gap changed layout or query", u.lines)
		}
		a.clickFilter(fieldMax+3, l.top+fieldY+14, true)
		r := u.search.Rows[l.index]
		if r.Min != "33.5" || r.Max != "" {
			t.Fatal("clear wrong bound", r)
		}
		u.box.Bottom = int32(u.px(header + footer + 2*rowHeight))
		u.arrangeFilters()
		if !u.more || len(u.lines) != 2 {
			t.Fatal("bad page size", u.lines)
		}
		for n := 0; n < 10 && u.more; n++ {
			a.scroll(-120)
		}
		if u.more || u.lines[len(u.lines)-1].index != 6 {
			t.Fatal("last page unreachable", u.lines)
		}
		for u.offset > 0 {
			a.scroll(120)
		}
		if u.lines[0].index != 0 {
			t.Fatal("cannot return to start")
		}
	}
}
func TestCraftSwitch(t *testing.T) {
	it, err := item.Parse(swordRU(t))
	if err != nil {
		t.Fatal(err)
	}
	a := application{ui: overlay{visible: true, canvas: canvas{dpi: 96}, box: rect{Bottom: 1000, Right: width}, search: trade.New(it)}}
	u := &a.ui
	u.search.Rows[0].Min = "215"
	u.search.Mode = trade.Instant
	u.arrangeFilters()
	toggle := func() { a.click(craftLeft+12, u.controlsTop()+12) }
	a.prices.link = "old"
	toggle()
	if !u.search.CraftBase || !u.search.SameBase || !u.search.LevelRow().Enabled || a.prices.link != "" || u.search.Mode != trade.Instant {
		t.Fatal("failed to activate craft preset")
	}
	u.search.LevelRow().Min = "72"
	u.search.PriceCurrency = "divine"
	toggle()
	if u.search.CraftBase || u.search.Rows[0].Min != "215" || u.search.PriceCurrency != "divine" {
		t.Fatal("lost original search or currency")
	}
	toggle()
	if u.search.LevelRow().Min != "72" {
		t.Fatal("lost craft search edits")
	}
}

func TestScopeControls(t *testing.T) {
	it, err := item.Parse(swordRU(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, dpi := range []int{96, 120, 144, 192} {
		a := application{ui: overlay{search: trade.New(it), visible: true, canvas: canvas{dpi: dpi}, box: rect{Bottom: 1800}}}
		u := &a.ui
		u.arrangeFilters()
		click := func(left int) {
			t.Helper()
			a.prices.link = "old"
			a.prices.hits = []trade.Listing{{Seller: "stale"}}
			u.compared = &a.prices.hits[0]
			a.click(u.px(left+12), u.px(scopeTop+10))
			if a.prices.link != "" || len(a.prices.hits) != 0 || u.compared != nil || a.cancelOffers != nil {
				t.Fatal("old prices or automatic search", dpi)
			}
		}
		click(margin)
		click(levelLeft)
		r := u.search.LevelRow()
		if !u.search.SameBase || !r.Enabled || r.Min != "79" {
			t.Fatal(u.search)
		}
		origin := point{1400, 360}
		a.prices.origin = origin
		for i, option := range rarityOptions {
			a.prices.link = "old"
			a.prices.hits = []trade.Listing{{Seller: "stale"}}
			u.compared = &a.prices.hits[0]
			choosePriceOption(t, &a, rarityMenu, i)
			if a.prices.origin != origin || u.search.Rarity != option.value || u.search.Item.Rarity != "Rare" || !u.search.SameBase || !r.Enabled || r.Min != "79" ||
				a.prices.link != "" || len(a.prices.hits) != 0 || u.compared != nil || a.cancelOffers != nil {
				t.Fatal("rarity changed other filters or retained previous prices", dpi, option)
			}
		}
		click(corruptionLeft)
		q, err := u.search.Payload()
		if err != nil || !strings.Contains(string(q), `"type":"Holy Longsword"`) || !strings.Contains(string(q), `"ilvl":{"min":79}`) || strings.Contains(string(q), "corrupted") || strings.Contains(string(q), "category") {
			t.Fatal(string(q), err)
		}
		click(corruptionLeft)
		if u.search.Corruption != trade.Corrupted {
			t.Fatal(u.search)
		}
		click(levelLeft)
		click(margin)
		click(corruptionLeft)
		if u.search.SameBase || r.Enabled || u.search.Corruption != trade.Uncorrupted {
			t.Fatal(u.search)
		}
	}
}

func TestPropertyButtons(t *testing.T) {
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nName\nRuby Ring\n--------\n+100(80-120) to maximum Life")
	if err != nil {
		t.Fatal(err)
	}
	for _, dpi := range []int{96, 144} {
		a := application{ui: overlay{visible: true, canvas: canvas{dpi: dpi}, search: trade.New(it)}}
		u := &a.ui
		r := &u.search.Rows[0]
		if u.search.Bounds != trade.BoundMin || r.Min != "100" || r.Max != "" {
			t.Fatal("expected Min on open", r)
		}
		r.Enabled = true
		for _, tc := range []struct {
			button int
			mode   trade.BoundMode
			lo, hi string
		}{
			{1, trade.BoundSuggested, "90", ""},
			{2, trade.BoundMax, "", "100"},
			{3, trade.BoundExact, "100", "100"},
			{0, trade.BoundMin, "100", ""},
		} {
			a.prices.link = "old"
			r.Min, r.Max = "1", "200"
			a.click(u.px(modeLeft+tc.button*modeWidth+10), u.px(modeTop+10))
			if u.search.Bounds != tc.mode || !r.Enabled || r.Min != tc.lo || r.Max != tc.hi || a.prices.link != "" {
				t.Fatal(dpi, tc, r)
			}
		}
	}
}

func TestQuickCheck(t *testing.T) {
	it, err := item.Parse(item.Example)
	if err != nil {
		t.Fatal(err)
	}
	a := application{ui: overlay{visible: true, canvas: canvas{dpi: 96}, box: rect{Bottom: 800}, search: trade.New(it)}}
	u := &a.ui
	u.arrangeFilters()
	const raw = `{"result":[{"id":"a","item":{"baseType":"Ruby Ring","rarity":"Rare","explicitMods":["+94 to maximum Life"]},"listing":{"account":{"name":"A","online":true},"price":{"currency":"exalted","amount":27}}},{"id":"b","item":{"baseType":"Ruby Ring","rarity":"Rare"},"listing":{"account":{"name":"B","online":true},"price":{"currency":"ex","amount":12}}}]}`
	lots, err := trade.ParseListings(raw, "Standard")
	if err != nil {
		t.Fatal(err)
	}
	a.prices.link = "filtered"
	a.setHits(lots[:1])
	y := u.tradeTop() + barHeight + 35
	a.click(150, y)
	if u.compared == nil {
		t.Fatal("missing comparison")
	}
	if v, ok := u.compared.Roll(u.search.Rows[1]); !ok || v != 94 {
		t.Fatal(v, ok)
	}
	if _, ok := u.compared.Roll(u.search.Rows[2]); ok {
		t.Fatal("invented missing roll")
	}
	a.click(150, y)
	if u.compared != nil || a.prices.link != "filtered" {
		t.Fatal("comparison changed filter")
	}
	a.click(modeLeft+2*modeWidth+5, modeTop+3)
	if len(a.prices.hits) != 0 {
		t.Fatal("stale comparison")
	}
	for _, r := range u.search.Rows {
		if r.Numeric() && !r.Fixed && (r.Min != "" || r.Max != r.Default(true)) {
			t.Fatal("Max should use the original roll", r)
		}
	}
}

const redemptionSample = `Item Class: Crossbows
Rarity: Unique
Redemption
Trarthan Cannon
--------
Quality: +20% (augmented)
Physical Damage: 309-717 (augmented)
Critical Hit Chance: 5.00%
Attacks per Second: 1.40
--------
Requires: Level 65, 100 (augmented) Str, 50 (augmented) Dex
--------
Sockets: S S
--------
Item Level: 82
--------
+30 to Spirit (rune)
--------
{ Implicit Modifier }
Cannot load or fire Ammunition
{ Implicit Modifier }
28(25-35)% increased Cooldown Recovery Rate for Grenade Skills
--------
{ Unique Modifier — Damage, Physical, Attack }
386(300-400)% increased Physical Damage
{ Unique Modifier — Damage, Critical }
Hits with this Weapon have no Critical Damage Bonus — Unscalable Value
{ Unique Modifier }
20(40-20)% reduced Cooldown Recovery Rate
{ Unique Modifier }
Gain 1 Explosive Rhythm every 1(1-2) time you use a Grenade Skill
Remove all Explosive Rhythm on reaching 10 to gain Explosive Fervour for 10 Seconds`

func TestClipboardGroups(t *testing.T) {
	it, err := item.Parse(redemptionSample)
	if err != nil {
		t.Fatal(err)
	}
	u := overlay{canvas: canvas{dpi: 96}, box: rect{Bottom: 1200}, search: trade.New(it)}
	check := func(want ...int) {
		t.Helper()
		u.arrangeFilters()
		n := 0
		for _, l := range u.lines {
			r := u.search.Rows[l.index]
			if r.Section == 0 {
				continue
			}
			// Dividers follow visible sections, even if a section starts with a hidden stat.
			if n >= len(want) || r.Label != it.Mods[want[n]].Text || l.divider != (n == 0 || it.Mods[want[n]].Section != it.Mods[want[n-1]].Section) {
				t.Fatalf("row %d: %s, divider %v, expected mod order %v", n, r.Label, l.divider, want)
			}
			n++
		}
		if n != len(want) {
			t.Fatalf("rendered %d mods, expected %v", n, want)
		}
	}
	check(2, 5, 6)
	u.showHidden = true
	check(0, 1, 2, 3, 4, 5, 6)
}

func choosePriceOption(t *testing.T, a *application, m priceMenu, i int) {
	t.Helper()
	u := &a.ui
	x, y, _ := u.menuButton(m)
	a.hoverMenu(u.px(x+9), u.px(y+11))
	if u.menuHot != m {
		t.Fatalf("missing menu hover %d", m)
	}
	a.click(u.px(x+9), u.px(y+11))
	if u.menu != m {
		t.Fatalf("menu %d not opened", m)
	}
	x, y = u.menuOrigin(m)
	x, y = u.px(x+18), u.px(y+i*menuRow+12)
	a.hoverMenu(x, y)
	if u.menuRowHot != i+1 {
		t.Fatal("missing option hover", i, u.menuRowHot)
	}
	a.priceHover(x, y)
	if a.prices.hover {
		t.Fatal("menu hovered listings underneath")
	}
	a.click(x, y)
	if u.menu != noMenu {
		t.Fatal("menu stayed open")
	}
}

func TestPriceCurrencyMenu(t *testing.T) {
	it, err := item.Parse(item.Example)
	if err != nil {
		t.Fatal(err)
	}
	for _, dpi := range []int{96, 120, 144, 192} {
		a := application{ui: overlay{visible: true, canvas: canvas{dpi: dpi}, search: trade.New(it)}}
		u := &a.ui
		for _, height := range []int{500, 1000} {
			u.box = rect{Bottom: int32(u.px(height))}
			u.arrangeFilters()
			u.search.Mode = trade.Available
			for _, i := range []int{1, 2, 3, 0} {
				a.prices.link = "old"
				a.prices.hits = []trade.Listing{{Seller: "stale"}}
				choosePriceOption(t, &a, currencyMenu, i)
				if a.prices.link != "" || len(a.prices.hits) > 0 || u.search.Mode != trade.Available || u.compared != nil {
					t.Fatal("currency selection affected other controls or kept results")
				}
				raw, err := u.search.Payload()
				if err != nil {
					t.Fatal(err)
				}
				id := []string{"", "exalted", "chaos", "divine"}[i]
				if id == "" && strings.Contains(string(raw), "trade_filters") || id != "" && !strings.Contains(string(raw), `"trade_filters":{"filters":{"price":{"option":"`+id+`"}}}`) {
					t.Fatal(string(raw))
				}
				link, err := u.search.URL("Standard")
				if err != nil || !strings.Contains(link, strings.ReplaceAll(url.QueryEscape(string(raw)), "+", "%20")) {
					t.Fatal(link, err)
				}
			}
		}
	}
}
