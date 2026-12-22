package desktop

import (
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"golang.org/x/sys/windows"
)

func TestIconResource(t *testing.T) {
	var module windows.Handle
	if err := windows.GetModuleHandleEx(2, nil, &module); err != nil {
		t.Fatal(err)
	}
	for _, size := range []uintptr{16, 20, 24, 32, 48, 256} {
		icon, _, err := loadImage.Call(uintptr(module), iconResource, 1, size, size, 0)
		if icon == 0 {
			t.Fatalf("load %dpx icon: %v", size, err)
		}
		destroyIcon.Call(icon)
	}
}

func TestWindowsABI(t *testing.T) {
	if unsafe.Sizeof(keyInput{}) != 40 || unsafe.Sizeof(wndClass{}) != 72 || unsafe.Sizeof(message{}) != 48 || unsafe.Sizeof(paintStruct{}) != 72 || unsafe.Sizeof(notifyIcon{}) != 976 {
		t.Fatalf("unexpected Win64 structure sizes: %d %d %d %d %d", unsafe.Sizeof(keyInput{}), unsafe.Sizeof(wndClass{}), unsafe.Sizeof(message{}), unsafe.Sizeof(paintStruct{}), unsafe.Sizeof(notifyIcon{}))
	}
}
func TestLayout(t *testing.T) {
	u := overlay{search: trade.Search{Item: item.Item{Base: "Ruby Ring"}, Rows: make([]trade.Row, 25)}, showHidden: true}
	defer u.release()
	for _, area := range []rect{{Left: -1920, Top: 0, Right: 0, Bottom: 1040}, {Left: 0, Top: -720, Right: 1280, Bottom: 0}, {Right: 640, Bottom: 480}} {
		for _, dpi := range []int{96, 120, 144, 192, 240} {
			for _, p := range []point{{area.Left, area.Top}, {area.Right - 1, area.Bottom - 1}} {
				u.layout(p, area, dpi)
				b := u.box
				if b.Left < area.Left || b.Top != area.Top || b.Right > area.Right || b.Bottom != area.Bottom || b.Right-b.Left != int32(u.px(width)) {
					t.Fatal(area, dpi, p, b)
				}
				if u.bufferHeight != int(area.Bottom-area.Top) || len(u.lines) < 1 || u.px(u.controlsTop()+footer) > u.bufferHeight {
					t.Fatal("filter area or footer clipped", area, dpi, u.lines)
				}
			}
		}
	}
}

func TestStashLeftPlacement(t *testing.T) {
	u := overlay{stash: &stashPanel{}}
	defer u.release()
	for _, tc := range []struct {
		area rect
		dpi  int
		top  int32
	}{
		{rect{Left: -1920, Right: 0, Bottom: 1080}, 96, 497},
		{rect{Left: 97, Top: 62, Right: 1377, Bottom: 782}, 96, 393},
		{rect{Left: 0, Top: -1440, Right: 2560, Bottom: 0}, 144, -778},
		{rect{Left: 127, Top: 54, Right: 1407, Bottom: 774}, 144, 195},
	} {
		area := tc.area
		for _, p := range []point{{area.Left, area.Top}, {area.Right - 1, area.Bottom - 1}} {
			u.layout(p, area, tc.dpi)
			if u.box.Left != panelX(area, point{x: area.Left}, int32(u.px(width))) || u.box.Top != tc.top || u.box.Bottom > area.Bottom {
				t.Fatal(tc, p, u.box)
			}
		}
	}
}

func TestStashAvoidPinsKeepsHeight(t *testing.T) {
	b := rect{Left: 666, Top: 497, Right: 1132, Bottom: 883}
	a := application{ui: overlay{stash: &stashPanel{}, box: b, canvas: canvas{dpi: 96}}}
	// Only the area above the pin is free.
	a.pins = map[uintptr]*application{1: {ui: overlay{box: rect{Left: 0, Top: 480, Right: 1920, Bottom: 900}}}}
	a.avoidPins(rect{Right: 1920, Bottom: 1080})
	if a.ui.box != b {
		t.Fatal(a.ui.box)
	}
}

func TestNativeOverlay(t *testing.T) {
	if os.Getenv("GOORB_UI_TEST") != "1" {
		t.Skip("requires interactive desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.EnumWindows(windows.NewCallback(func(h, _ uintptr) uintptr {
		if isGame(h) {
			c := inspectClient(h, true)
			if c.state != clientRecognized && c.state != clientElevated {
				t.Error("inconsistent game detection", c)
			}
			t.Log("Recognized a running PoE 2 client", c.exe, "native window", nativeGameWindow(h), "elevated above GoOrb", c.state == clientElevated)
		}
		// Completing the enumeration keeps a match distinct from API failure.
		return 1
	}), nil); err != nil {
		t.Error(err)
	}
	app = application{cfg: config.Config{Hotkey: "CTRL+D", Leagues: []string{"Standard", "Hardcore"}}}
	app.leagues.Mode = trade.Instant
	if err := app.createOverlay(); err != nil {
		t.Fatal(err)
	}
	defer app.destroyOverlay()
	// Deliver only the tray callback, without displaying a notification.
	clicks := 0
	app.balloonClick = func() { clicks++ }
	sendMessage.Call(app.hwnd, wmTray, 1, 0x405)
	sendMessage.Call(app.hwnd, wmTray, 1, 0x405)
	if clicks != 1 || app.balloonClick != nil {
		t.Fatal("notification action should run once", clicks)
	}
	resources := user.NewProc("GetGuiResources")
	count := func() uintptr { v, _, _ := resources.Call(uintptr(windows.CurrentProcess()), 0); return v }
	before := foreground()
	start := time.Now()
	app.present(item.Example)
	first := time.Since(start)
	u := &app.ui
	if u.dc == 0 || u.bmp == 0 || !u.visible || app.outsideHook == 0 || len(u.lines) != 4 || u.search.Rows[u.lines[0].index].Kind != "pseudo" {
		t.Fatalf("paint failure: %+v", u)
	}
	if before != foreground() {
		t.Fatal("overlay took focus")
	}
	checkPanelClicks(t)
	checkItemMarker(t)
	checkAltHover(t)
	if u.search.Mode != trade.Instant {
		t.Fatal("missing tray default", u.search.Mode)
	}
	choosePriceOption(t, &app, listingMenu, 2)
	if u.search.Mode != trade.Available || app.leagues.Mode != trade.Instant {
		t.Fatal("expected a temporary switch to both listing types")
	}
	initial := count()
	app.priceHover(u.px(120), u.px(u.tradeTop()+barHeight+12))
	if !app.prices.hover {
		t.Fatal("expected pending price lookup")
	}
	sendMessage.Call(app.hwnd, 0x2a3, 0, 0) // WM_MOUSELEAVE
	app.startPrice()
	if !u.visible || app.outsideHook == 0 || app.prices.hover || app.prices.link != "" {
		t.Fatal("leaving the panel should only cancel hover")
	}
	prev := app.generation
	var samples []time.Duration
	for range 60 {
		app.hide()
		if len(u.search.Rows) > 0 || app.outsideHook != 0 {
			t.Fatal("retained old filters")
		}
		var bounds rect
		user.NewProc("GetClientRect").Call(app.hwnd, uintptr(unsafe.Pointer(&bounds)))
		if bounds.Right != 0 || bounds.Bottom != 0 {
			t.Fatal("popup did not collapse", bounds)
		}
		start = time.Now()
		app.present(item.Example)
		samples = append(samples, time.Since(start))
		if u.search.Mode != trade.Instant {
			t.Fatal("previous item's custom mode carried over")
		}
		if !u.visible {
			t.Fatal("cursor left overlay during test")
		}
	}
	slices.Sort(samples)
	t.Logf("first %v, median %v, p95 %v, GDI %d -> %d, DPI %d", first, samples[30], samples[56], initial, count(), u.dpi)
	if count() > initial+1 {
		t.Fatal("GDI growth")
	}
	sendMessage.Call(app.hwnd, wmDismiss, prev, 0)
	if !u.visible {
		t.Fatal("stale click dismissed the new item")
	}
	app.click(u.px(200), u.px(16))
	if u.menu != leagueMenu {
		t.Fatal("league menu did not open")
	}
	app.click(u.px(200), u.px(16))
	app.click(u.px(modeLeft+3*modeWidth+8), u.px(modeTop+15))
	if app.leagues.Name() != "Standard" || u.search.Bounds != trade.BoundExact {
		t.Fatal("league or mode")
	}
	app.click(u.px(collapseEnd+20), u.px(u.controlsTop()+12))
	primary := &u.search.Rows[u.lines[0].index]
	if primary.Kind != "implicit" {
		t.Fatal("expected implicit first")
	}
	origin := scaleFor(*primary).pixel(28)
	app.click(u.px(origin), u.px(header+sliderY))
	if u.drag.row != primary {
		t.Fatal("slider did not capture first row")
	}
	app.moveDrag(u.px(sliderLeft))
	updateWindow.Call(app.hwnd)
	if primary.Min != "0" || primary.Max != "28" {
		t.Fatal("wrong bound moved", primary)
	}
	app.moveDrag(u.px(origin - 3))
	app.endDrag()
	if u.drag.row != nil || primary.Min != "28" || foreground() != before {
		t.Fatal("snap, release or focus", u.drag.row != nil, primary.Min, foreground() == before)
	}
	app.click(u.px(fieldMin+12), u.px(header+fieldY+15))
	if u.edit == 0 {
		t.Fatal("edit unavailable")
	}
	sendMessage.Call(u.edit, 0xc, 0, uintptr(unsafe.Pointer(wide("12"))))
	wheelAtField(&app, fieldMin, 60)
	if editorText(u.edit) != "12" {
		t.Fatal("partial wheel tick")
	}
	wheelAtField(&app, fieldMin, 60)
	if editorText(u.edit) != "13" {
		t.Fatal("missed wheel tick")
	}
	wheelAtField(&app, margin, 120)
	if u.edit == 0 || primary.Min != "28" || editorText(u.edit) != "13" {
		t.Fatal("scrolling over the label committed the draft")
	}
	u.finishEdit(false)
	if primary.Min != "28" {
		t.Fatal("wheel cancel")
	}
	app.click(u.px(fieldMin+12), u.px(header+fieldY+15))
	sendMessage.Call(u.edit, 0xc, 0, uintptr(unsafe.Pointer(wide("14"))))
	wheelAtField(&app, fieldMin, -240)
	app.priceHover(u.px(120), u.px(u.tradeTop()+barHeight+12))
	if u.edit == 0 || app.prices.link != "" {
		t.Fatal("lookup before hover delay")
	}
	app.startPrice()
	want, err := u.search.URL(app.leagues.Name())
	if err != nil || u.edit != 0 || primary.Min != "12" || app.prices.filterError != "" || app.prices.link != want {
		t.Fatal("hover must use last edit without Enter", app.prices.filterError, err)
	}
	app.priceHover(-1, -1)
	primary.Decimal = true
	app.click(u.px(fieldMax+12), u.px(header+fieldY+15))
	sendMessage.Call(u.edit, 0xc, 0, uintptr(unsafe.Pointer(wide("27,99"))))
	wheelAtField(&app, fieldMax, 120)
	if editorText(u.edit) != "28" {
		t.Fatal("decimal step", editorText(u.edit))
	}
	u.finishEdit(true)
	primary.Decimal = false
	app.present(swordRU(t))
	u.search.Rows[0].Min = "215"
	app.click(u.px(craftLeft+12), u.px(u.controlsTop()+12))
	if !u.search.CraftBase {
		t.Fatal("missing craft mode before pin")
	}
	checkPinnedWindows(t)
	app.present("invalid")
	if u.search.Item.Base != "" || len(u.search.Rows) != 0 {
		t.Fatal("stale item")
	}
	sendMessage.Call(app.hwnd, wmDismiss, app.generation, 0)
	if u.visible || app.outsideHook != 0 {
		t.Fatal("outside click did not dismiss the panel")
	}
	checkStashEditor(t)
	checkCommandEditor(t)
	checkLimitWindow(t)
	checkListingComparison(t)
}

func checkAltHover(t *testing.T) {
	t.Helper()
	u := &app.ui
	x, y := u.px(100), u.px(u.tradeTop()+barHeight+10)
	app.priceHover(x, y)
	if !app.prices.hover {
		t.Fatal("expected a pending hover")
	}
	anchor, box := app.prices.origin, u.box
	app.setAltHidden(true)
	app.startPrice() // A timer already in the message queue must do nothing.
	app.setAltHidden(false)
	// Model the restored panel under the cursor without moving the real mouse.
	p := app.prices.hoverOrigin
	u.box.Left, u.box.Top = p.x-int32(x), p.y-int32(y)
	u.box.Right, u.box.Bottom = u.box.Left+(box.Right-box.Left), u.box.Top+(box.Bottom-box.Top)
	sendMessage.Call(app.hwnd, 0x2a3, 0, 0) // delayed WM_MOUSELEAVE
	app.priceHover(x, y)
	if app.prices.origin != anchor || app.prices.hover || app.prices.link != "" || app.prices.loading {
		t.Fatal("Alt caused a search or moved the panel anchor")
	}
	app.priceHover(x+1, y)
	if !app.prices.hover {
		t.Fatal("real movement must resume hover")
	}
	u.box = box
	app.priceHover(-1, -1)
}

func TestMarkerPixel(t *testing.T) {
	for _, radius := range []float64{7, 10, 15, 40} {
		if markerPixel(0, radius) != 0xffffdb4c || markerPixel(radius*0.76, radius) != 0xffffdb4c ||
			markerPixel(radius*0.45, radius) != 0 || markerPixel(radius*1.1, radius) != 0 {
			t.Fatal("expected a gold centre and ring separated by clear space", radius)
		}
	}
}

func checkItemMarker(t *testing.T) {
	t.Helper()
	before := foreground()
	visible := func() bool {
		ok, _, _ := user.NewProc("IsWindowVisible").Call(app.marker.hwnd)
		return ok != 0
	}
	check := func(p point, r int32) {
		t.Helper()
		var b rect
		getWindowRect.Call(app.marker.hwnd, uintptr(unsafe.Pointer(&b)))
		if !visible() || b != (rect{Left: p.x - r, Top: p.y - r, Right: p.x + r + 1, Bottom: p.y + r + 1}) {
			t.Fatal("marker placement", b, p, r)
		}
		h, _, _ := user.NewProc("WindowFromPoint").Call(uintptr(uint32(p.x)) | uintptr(uint32(p.y))<<32)
		if h == app.marker.hwnd || foreground() != before {
			t.Fatal("marker intercepts mouse or takes focus")
		}
	}
	area, _ := screen(cursor())
	app.game = app.hwnd // stand-in for a client, without sending any game input
	app.copyOrigin = point{area.Left + 40, area.Top + 100}
	app.present(item.Example)
	check(app.copyOrigin, int32(app.ui.px(10)))
	app.setAltHidden(true)
	if visible() {
		t.Fatal("marker obscures item during inspection")
	}
	app.setAltHidden(false)
	check(app.copyOrigin, int32(app.ui.px(10)))
	p := point{area.Right - 40, area.Top + 200}
	app.marker.show(app.hwnd, p, 15)
	check(p, 15)
	app.showError("test")
	if visible() {
		t.Fatal("stale marker after copy error")
	}
	app.present(item.Example)
	check(app.copyOrigin, int32(app.ui.px(10)))
	app.game, app.copyOrigin = 0, point{}
	app.pin()
	if visible() || len(app.pins) != 1 {
		t.Fatal("marker should disappear on pin")
	}
	for _, pin := range app.pins {
		pin.unpin()
	}
	app.setAltHidden(true)
	app.setAltHidden(false)
	if visible() {
		t.Fatal("unpin restored a stale marker")
	}
	app.present(item.Example)
}

// Exercise the real window procedure without sending any input to the game.
func checkPanelClicks(t *testing.T) {
	t.Helper()
	u := &app.ui
	generation := app.generation
	b := u.box
	u.box = rect{} // WM_MOVE hasn't delivered the new position yet.
	if app.outsideClick(0x201, point{b.Left + 10, b.Top + 50}) || !app.outsideClick(0x201, point{b.Right, b.Top}) {
		t.Fatal("click did not use the current window bounds")
	}
	u.box = b
	click := func(x, y int) {
		t.Helper()
		y = u.px(y)
		px := u.px(x)
		pt := point{u.box.Left + int32(px), u.box.Top + int32(y)}
		if app.outsideClick(0x201, pt) {
			t.Fatal("filter classified as outside", x)
		}
		if activate, _, _ := sendMessage.Call(app.hwnd, 0x21, 0, 1|0x201<<16); activate != 3 {
			t.Fatal("filter activated overlay", activate)
		}
		coords := uintptr(px) | uintptr(y)<<16
		sendMessage.Call(app.hwnd, 0x201, 1, coords)
		sendMessage.Call(app.hwnd, 0x202, 0, coords)
		updateWindow.Call(app.hwnd)
		if !u.visible || app.generation != generation || app.outsideHook == 0 {
			t.Fatal("click dismissed panel", x)
		}
	}
	click(margin+16, 50)
	for _, x := range []int{margin + 16, levelLeft + 16, corruptionLeft + 16} {
		click(x, scopeTop+modeHeight/2)
	}
	click(margin+16, header+12)
	if !u.search.SameBase || !u.search.LevelRow().Enabled || u.search.Corruption != trade.AnyCorruption {
		t.Fatal("scope controls did not toggle")
	}
	// Windows may report no active window between two foreground events.
	app.updateFocus(0, false)
	if !app.blurPending || !u.visible || !u.search.SameBase {
		t.Fatal("transient focus loss dismissed the panel")
	}
	app.updateFocus(app.hwnd, false)
	sendMessage.Call(app.hwnd, 0x113, timerBlur, 0)
	if app.blurPending || !u.visible || !u.search.SameBase || app.generation != generation {
		t.Fatal("stale focus timer dismissed the panel")
	}
	app.updateFocus(0, false)
	app.updateFocus(0, true)
	if app.blurPending || u.visible || app.outsideHook != 0 {
		t.Fatal("confirmed focus loss did not dismiss the panel")
	}
	app.present(item.Example)
}

func BenchmarkLocalSearch(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		it, err := item.Parse(item.Example)
		if err != nil {
			b.Fatal(err)
		}
		s := trade.New(it)
		if _, err := s.URL("Standard"); err != nil {
			b.Fatal(err)
		}
	}
}
