package desktop

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestRateColors(t *testing.T) {
	for pct, fg := range map[int]uintptr{-1: dim, 0: mint, 69: mint, 70: limitYellow, 89: limitYellow, 90: red, 100: red, 120: red} {
		if limitColor(pct) != fg {
			t.Error(pct)
		}
	}
	now := time.Now()
	s := market.RateSnapshot{Observed: now, Windows: []market.RateWindow{
		{Used: 360, Limit: 600, Period: 6 * time.Hour},
		{Used: 4, Limit: 5, Period: 10 * time.Second},
	}}
	for _, tc := range []struct {
		age  time.Duration
		text string
		fg   uintptr
	}{
		{0, "80%", limitYellow}, {10 * time.Second, "60%", mint}, {6 * time.Hour, "—", dim},
	} {
		if text, fg := limitSummary(s, now.Add(tc.age)); text != tc.text || fg != tc.fg {
			t.Error(tc, text, fg)
		}
	}
	s.RetryUntil = now.Add(8 * time.Second)
	if text, fg := limitSummary(s, now.Add(500*time.Millisecond)); fg != red || text != "8s" {
		t.Fatal(text, fg)
	}
}

func TestRateLimitGuardPreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leagues.json")
	a := application{configDir: filepath.Dir(path), leagues: config.LoadLeagues(path, nil), offerClient: market.New()}
	a.exchange.client = market.New()
	if a.leagues.DisableRateLimitGuard {
		t.Fatal("guard disabled by default")
	}
	a.activateSetting(settingGuard)
	a.setLimitMode(true)
	a.marketResult(marketResult{leagues: []string{"Next"}})
	a.leagues = config.LoadLeagues(path, nil)
	if !a.leagues.DisableRateLimitGuard || !a.leagues.ShowRateLimit {
		t.Fatal(a.leagues)
	}
	a.activateSetting(settingGuard)
	if saved := config.LoadLeagues(path, nil); saved.DisableRateLimitGuard || !saved.ShowRateLimit {
		t.Fatal(saved)
	}
}

func TestRateExtraMenu(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	path := filepath.Join(t.TempDir(), "leagues.json")
	a := application{configDir: filepath.Dir(path), leagues: config.LoadLeagues(path, nil)}
	for _, ms := range []int64{0, -500, 499, 777, 10500} {
		if (config.Leagues{RateLimitExtraMS: ms}).LimitExtra() != 2*time.Second {
			t.Fatal("bad default", ms)
		}
	}
	for _, ms := range []int64{2000, 500, 10000} {
		if ms != 2000 {
			p := a.leagues
			p.RateLimitExtraMS = ms
			a.applyLeagues(p)
			a.setLimitMode(!p.ShowRateLimit)
			a.marketResult(marketResult{leagues: []string{"Next"}})
			a.leagues = config.LoadLeagues(path, nil)
		}
		if a.leagues.LimitExtra().Milliseconds() != ms {
			t.Fatal("wrong saved buffer", a.leagues)
		}
		a.openList(settingExtra, -1)
		choices := a.settings.list.choices
		if len(choices) != 20 {
			t.Fatal(len(choices))
		}
		for index, c := range choices {
			i, id := uintptr(index), c.id
			want := int64(i+1) * 500
			if id != firstExtra+i || extraForMenu(id).Milliseconds() != want || c.selected != (ms == want) {
				t.Fatal(ms, want, id, c)
			}
		}
	}
}

func TestRateDisplayPreferenceAndLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	path := filepath.Join(t.TempDir(), "leagues.json")
	a := application{configDir: filepath.Dir(path), leagues: config.LoadLeagues(path, nil)}
	if a.leagues.ShowRateLimit {
		t.Fatal("separate window should be opt-in")
	}
	p := a.leagues
	p.ShowRateLimit = true
	a.applyLeagues(p)
	a.marketResult(marketResult{leagues: []string{"Next"}})
	if !config.LoadLeagues(path, nil).ShowRateLimit {
		t.Fatal("rate display lost after league refresh")
	}
	u := &a.ui
	defer u.release()
	it, err := item.Parse(item.Example)
	if err != nil {
		t.Fatal(err)
	}
	h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal("missing test window")
	}
	defer destroyWindow.Call(h)
	a.hwnd = h
	u.visible = true
	u.limitBar = limitBarHeight
	u.search = trade.New(it)
	for _, dpi := range []int{96, 120, 144, 192} {
		area := rect{Right: 1280, Bottom: 720}
		u.exchange = ""
		u.layout(point{}, area, dpi)
		y := int(u.box.Bottom-u.box.Top) - 4
		a.priceHover(50, y)
		a.startPrice()
		if !u.limitHover || a.prices.hover || a.prices.link != "" || u.tradeTop()+barHeight+52+a.listingRows()*listingHeight > u.height()-limitBarHeight {
			t.Fatal("limits overlapped listings or started search", dpi)
		}
		a.priceHover(-1, -1)
		u.exchange = "Divine Orb"
		u.layout(point{}, area, dpi)
		a.priceHover(50, int(u.box.Bottom-u.box.Top)-5)
		if !u.limitHover || u.height() < exchangeHeight+limitBarHeight-1 || u.box.Bottom > area.Bottom {
			t.Fatal(u.box, dpi)
		}
		a.priceHover(-1, -1)
	}
}

func TestLimitPosition(t *testing.T) {
	area := rect{Left: -1920, Top: -100, Bottom: 980}
	for _, dpi := range []int{96, 120, 144, 192} {
		for _, x := range []int32{-1900, -5} {
			u := overlay{canvas: canvas{dpi: dpi}}
			pw := int32(u.px(width))
			left := panelX(area, point{x: x}, pw)
			u.box = rect{Left: left, Top: area.Top, Right: left + pw, Bottom: area.Bottom}
			u.attachSide(area, point{x: x}, 9)
			window := u.windowBox()
			side := u.limitSide
			if u.mainBox(window) != u.box || window.Right > area.Right || window.Left < area.Left || side.Top <= 0 || side.Bottom != window.Bottom-window.Top {
				t.Fatal("limits outside client", u.box, side, window)
			}
			if side.Left == 0 && window.Left+side.Right != u.box.Left || side.Left != 0 && window.Left+side.Left != u.box.Right {
				t.Fatal("gap at panel edge", side, u.box)
			}
		}
	}
}

func checkLimitWindow(t *testing.T) {
	t.Helper()
	app.game = 0
	app.configDir = t.TempDir()
	app.leagues = config.LoadLeagues(app.leaguePath(), nil)
	u := &app.ui
	app.present(item.Example)
	if u.limitBar != limitBarHeight || u.limitSide != (rect{}) {
		t.Fatal("missing default compact bar")
	}
	app.hide()
	app.setLimitMode(true)
	if len(app.pins) != 0 || u.visible || !config.LoadLeagues(app.leaguePath(), nil).ShowRateLimit {
		t.Fatal("tray must not open a window")
	}
	app.present(item.Example)
	if len(app.pins) != 0 || u.limitBar != 0 || u.limitSide == (rect{}) {
		t.Fatal("missing attached limits")
	}
	r := u.limitSide
	b := u.windowBox()
	sidePt := point{b.Left + r.Left + 12, b.Bottom - 12}
	hole := point{sidePt.x, b.Top + 8}
	if app.outsideClick(0x201, sidePt) || !app.outsideClick(0x201, hole) {
		t.Fatal("incorrect outside click test", b, r)
	}
	oldMain := u.box
	setWindowPos.Call(app.hwnd, 0, uintptr(b.Left+3), uintptr(b.Top+4), 0, 0, 0x15)
	if u.box.Left != oldMain.Left+3 || u.box.Top != oldMain.Top+4 || u.limitSide != r || u.windowBox().Left != b.Left+3 {
		t.Fatal("attached limits did not follow main window", u.box, r)
	}
	setWindowPos.Call(app.hwnd, 0, uintptr(b.Left), uintptr(b.Top), 0, 0, 0x15)
	region, _, _ := createRectRgn.Call(0, 0, 0, 0)
	defer deleteObject.Call(region)
	if kind, _, _ := user.NewProc("GetWindowRgn").Call(app.hwnd, region); kind != 3 {
		t.Fatal("expected a single L-shaped window", kind)
	}
	for _, pt := range []point{sidePt, hole} {
		in, _, _ := gdi.NewProc("PtInRegion").Call(region, uintptr(pt.x-b.Left), uintptr(pt.y-b.Top))
		if (in != 0) != (pt == sidePt) {
			t.Fatal("unexpected region hit", pt)
		}
	}
	pos := uintptr(r.Left+12) | uintptr(r.Bottom-12)<<16
	sendMessage.Call(app.hwnd, 0x200, 0, pos)
	sendMessage.Call(app.hwnd, 0x201, 0, pos)
	app.startPrice()
	if !u.limitHover || app.prices.hover || app.prices.link != "" || !u.visible {
		t.Fatal("limit click triggered a search or dismissed panel")
	}
	sendMessage.Call(app.hwnd, 0x201, 0, uintptr(u.mainInset()+u.px(fieldMin+8))|uintptr(u.px(header+fieldY+8))<<16)
	if u.edit == 0 {
		t.Fatal("field position shifted")
	}
	u.finishEdit(false)
	sendMessage.Call(app.hwnd, 0x100, vkEscape, 1<<30)
	if !u.visible {
		t.Fatal("repeat closed panel")
	}
	sendMessage.Call(app.hwnd, 0x100, vkEscape, 0)
	if u.visible || u.limitSide != (rect{}) {
		t.Fatal("local Esc did not dismiss both parts")
	}
	app.present("Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 2/10")
	if u.exchange == "" || u.limitSide == (rect{}) || u.height() < exchangeHeight-1 {
		t.Fatal("currency limits")
	}
	app.prices.link = "cached"
	app.setLimitMode(false)
	if u.limitBar != limitBarHeight || u.limitSide != (rect{}) || len(app.pins) != 0 || app.prices.link != "cached" {
		t.Fatal("compact mode did not restore footer")
	}
	app.escapeShortcut = keyShortcut{key: vkEscape}
	esc := &keyboardEvent{vk: vkEscape}
	if !app.consumeEscape(esc) {
		t.Fatal("Esc passed to game")
	}
	var msg message
	if ok, _, _ := user.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg)), app.hwnd, wmDismiss, wmDismiss, 1); ok == 0 || msg.l != vkEscape {
		t.Fatal("missing Esc dismissal")
	}
	dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	if u.visible || !app.consumeEscape(esc) || !app.consumeEscape(&keyboardEvent{vk: vkEscape, flags: 0x80}) || app.consumeEscape(esc) {
		t.Fatal("Esc repeat or release leaked, or next Esc blocked")
	}
}
