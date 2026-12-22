package desktop

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestManualRefresh(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(h)
	it, err := item.Parse(heartOfTheWell)
	if err != nil {
		t.Fatal(err)
	}
	s := trade.New(it)
	s.Mode = trade.Available
	s.Rows[0].Enabled = true
	s.Rows[0].Min, s.Rows[0].Max = "9", "12"
	body, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Rate-Limit-Rules", "Ip")
		w.Header().Set("X-Rate-Limit-Ip", "5:10:30")
		w.Header().Set("X-Rate-Limit-Ip-State", "1:10:0")
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/search/poe2/Standard" || string(b) != string(body) {
			t.Errorf("filter drift %s %s", r.URL, b)
		}
		if _, err := fmt.Fprintf(w, `{"result":[{"id":"x","listing":{"price":{"amount":%d,"currency":"exalted"},"account":{"name":"Fixture"}}}]}`, calls.Add(1)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	a := &application{hwnd: h, marketContext: t.Context(), inbox: make(chan marketResult, 4), cfg: config.Config{ListingsURL: server.URL}, offerClient: market.New()}
	a.ui = overlay{visible: true, canvas: canvas{dpi: 96}, search: s, box: rect{Right: width, Bottom: 850}}
	defer a.resetPrices()
	a.click(refreshLeft+12, 15)
	if a.cancelOffers == nil || a.prices.hover {
		t.Fatal("manual refresh needs no hover")
	}
	// Move a live request into a pin, then change the main search before the response arrives.
	p := &application{parent: a, hwnd: h, marketContext: a.marketContext, offerClient: a.offerClient, cfg: a.cfg, leagues: config.Leagues{Selected: "Standard"}, ui: a.ui}
	defer p.resetPrices()
	a.pins = map[uintptr]*application{h: p}
	a.moveListingsTo(p)
	a.resetPrices()
	a.leagues.Selected = "Other"
	a.ui.search = trade.New(it)
	next := func() {
		t.Helper()
		select {
		case r := <-a.inbox:
			if r.err != nil {
				t.Fatal(r.err)
			}
			a.marketResult(r)
		case <-time.After(4 * time.Second):
			t.Fatal("timed out")
		}
	}
	next()
	if s := p.listingStatus(); p.cancelOffers == nil || !strings.Contains(s.title, "POST /search") || !strings.Contains(s.title, " s · ") {
		t.Fatal("missing request timer on pin", s)
	}
	next()
	if len(a.prices.hits) != 0 || len(p.prices.hits) != 1 || p.prices.hits[0].Amount != 1 {
		t.Fatal("wrong request owner")
	}
	p.click(refreshLeft+12, 15)
	p.click(refreshLeft+12, 15)
	if p.cancelOffers == nil || p.prices.hits[0].Amount != 1 {
		t.Fatal("lost prior rows during refresh")
	}
	next()
	next()
	if len(p.prices.hits) != 1 || p.prices.hits[0].Amount != 2 || calls.Load() != 2 || len(a.prices.hits) != 0 {
		t.Fatal("cache, duplicate or wrong window", calls.Load())
	}
	if got := a.offerCache[p.prices.link].Rows; len(got) != 1 || got[0].Amount != 2 {
		t.Fatal("stale cache")
	}
}

func checkPinResize(t *testing.T, p *application, w, h int) {
	t.Helper()
	u := &p.ui
	b := u.box
	for _, tc := range []struct {
		x, y int32
		hit  uintptr
	}{
		{b.Left, b.Top, 13}, {b.Right - 1, b.Top, 14}, {b.Left, b.Bottom - 1, 16}, {b.Right - 1, b.Bottom - 1, 17},
		{b.Left, b.Top + 25, 10}, {b.Right - 1, b.Top + 25, 11}, {b.Left + 30, b.Top, 12}, {b.Left + 30, b.Bottom - 1, 15},
	} {
		pos := uintptr(uint16(tc.x)) | uintptr(uint16(tc.y))<<16
		if got, _, _ := sendMessage.Call(p.hwnd, 0x84, 0, pos); got != tc.hit {
			t.Fatal("resize edge", tc, got)
		}
	}
	var limits [5]point
	sendMessage.Call(p.hwnd, 0x24, 0, uintptr(unsafe.Pointer(&limits)))
	if limits[3] != u.pinMinimum() || limits[3].x <= 0 || limits[3].y <= 0 {
		t.Fatal("incorrect minimum track size", limits)
	}
	b.Right, b.Bottom = b.Left+int32(u.px(w)), b.Top+int32(u.px(h))
	sendMessage.Call(p.hwnd, 0x214, 8, uintptr(unsafe.Pointer(&b)))
	setWindowPos.Call(p.hwnd, 0, 0, 0, uintptr(u.px(w)), uintptr(u.px(h)), 0x16)
	updateWindow.Call(p.hwnd)
	var client rect
	getClientRect.Call(p.hwnd, uintptr(unsafe.Pointer(&client)))
	if !u.userSized || u.box != b || u.dc == 0 || u.bufferWidth != int(client.Right) || u.bufferHeight != int(client.Bottom) || u.panelWidth() != w || u.height() < h-1 {
		t.Fatal("resize", b, u.box, client, u.bufferWidth, u.bufferHeight, u.userSized)
	}
	sendMessage.Call(p.hwnd, 0x232, 0, 0) // WM_EXITSIZEMOVE
	sendMessage.Call(p.hwnd, 0x85, 1, 0)  // WM_NCPAINT, whole frame
	sendMessage.Call(p.hwnd, 0x86, 0, 0)  // WM_NCACTIVATE
	// The resize frame must never cover pixels in the pin's client area.
	dc, _, _ := getDC.Call(p.hwnd)
	defer releaseDC.Call(p.hwnd, dc)
	pixel := gdi.NewProc("GetPixel")
	x, y := client.Right/2, client.Bottom/2
	for _, pt := range []point{{x, 3}, {x, client.Bottom - 4}, {3, y}, {client.Right - 4, y}} {
		want, _, _ := pixel.Call(u.dc, uintptr(pt.x), uintptr(pt.y))
		got, _, _ := pixel.Call(dc, uintptr(pt.x), uintptr(pt.y))
		if got != want {
			t.Errorf("pin edge %v after resize: got %#x, want %#x", pt, got, want)
		}
	}
}

// Called with an actual GoOrb window on the interactive test desktop. No
// injected mouse input, network requests or clipboard access.
func checkPinnedWindows(t *testing.T) {
	t.Helper()
	u := &app.ui
	want, err := u.search.URL(app.leagues.Name())
	if err != nil {
		t.Fatal(err)
	}
	app.prices.link = want
	for i := range 10 {
		app.prices.hits = append(app.prices.hits, trade.Listing{Seller: "Fixture", Amount: float64(i + 1), Currency: "exalted"})
	}
	app.click(u.px(pinLeft+10), u.px(15))
	if u.visible || len(app.pins) != 1 || app.outsideHook != 0 {
		t.Fatal("pin failed")
	}
	var p *application
	for _, p = range app.pins {
	}
	updateWindow.Call(p.hwnd)
	if p.ui.dc == 0 || p.ui.height() >= 400 || len(p.ui.lines) > 0 || len(p.prices.hits) != 10 {
		t.Fatal("not a compact list")
	}
	b := p.ui.box
	hit := func(x int) uintptr {
		pt := uintptr(uint16(b.Left+int32(p.ui.px(x)))) | uintptr(uint16(b.Top+int32(p.ui.px(14))))<<16
		res, _, _ := sendMessage.Call(p.hwnd, 0x84, 0, pt)
		return res
	}
	if hit(70) != 2 || hit(refreshLeft+10) != 1 || hit(pinLeft+10) != 1 || hit(closeLeft+10) != 1 {
		t.Fatal("title hit regions")
	}
	setWindowPos.Call(p.hwnd, 0, uintptr(b.Left+8), uintptr(b.Top+15), 0, 0, 0x15)
	if p.ui.box.Left != b.Left+8 || p.ui.box.Top != b.Top+15 || !app.overPin(point{p.ui.box.Left, p.ui.box.Top}) {
		t.Fatal("window move", b, p.ui.box)
	}
	p.scroll(-1)
	if p.prices.scroll != 1 {
		t.Fatal("pin scrolling")
	}
	checkPinResize(t, p, 550, pinChrome+10*listingHeight)
	if p.listingRows() != 10 || p.prices.scroll != 0 {
		t.Fatal("large pin", p.listingRows(), p.prices.scroll)
	}
	checkPinResize(t, p, 370, pinHeight(3))
	p.setHits(p.prices.hits)
	if p.listingRows() != 3 || p.ui.panelWidth() != 370 {
		t.Fatal("refresh reset pin size")
	}
	app.present(heartOfTheWell)
	if !u.visible || !p.ui.visible || len(app.pins) != 1 || p.prices.link != want {
		t.Fatal("new price check replaced pin")
	}
	app.click(u.px(pinLeft+10), u.px(15))
	if len(app.pins) != 2 {
		t.Fatal("second pin")
	}
	for h := range app.pins {
		if h != p.hwnd {
			sendMessage.Call(h, 0x10, 0, 0)
		}
	}
	if len(app.pins) != 1 || !p.ui.visible {
		t.Fatal("close affected other window")
	}
	_, unpin, _ := p.ui.titleButtons()
	sendMessage.Call(p.hwnd, 0x201, 1, uintptr(p.ui.px(unpin+10))|uintptr(p.ui.px(15))<<16)
	got, err := u.search.URL(app.leagues.Name())
	if err != nil || got != want || len(app.pins) != 0 || len(app.prices.hits) != 10 || !u.visible {
		t.Fatal("unpin lost filters or rows", err)
	}
	app.click(u.px(craftLeft+12), u.px(u.controlsTop()+12))
	if u.search.CraftBase || u.search.Rows[0].Min != "215" {
		t.Fatal("unpin lost alternate filters")
	}
	app.present("Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 2/10")
	app.click(u.px(pinLeft+10), u.px(15))
	if len(app.pins) != 1 {
		t.Fatal("currency pin")
	}
	for h, c := range app.pins {
		updateWindow.Call(h)
		if c.ui.exchange != "Divine Orb" || c.ui.dc == 0 || c.ui.panelWidth() != exchangePinWidth || c.ui.height() > exchangePinHeight+1 {
			t.Fatal("currency rendering")
		}
		checkPinResize(t, c, 320, 154)
		_, unpin, _ := c.ui.titleButtons()
		c.click(c.ui.px(unpin+12), c.ui.px(15))
		if !u.visible || u.exchange != "Divine Orb" || u.panelWidth() != width || u.height() < exchangeHeight-1 {
			t.Fatal("unpin did not restore full exchange")
		}
	}
}
