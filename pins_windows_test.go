package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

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
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/search/poe2/Standard" || string(b) != string(body) {
			t.Errorf("filter drift %s %s", r.URL, b)
		}
		fmt.Fprintf(w, `{"result":[{"id":"x","listing":{"price":{"amount":%d,"currency":"exalted"},"account":{"name":"Fixture"}}}]}`, calls.Add(1))
	}))
	defer server.Close()
	a := &application{hwnd: h, marketContext: t.Context(), inbox: make(chan marketResult, 4), cfg: config{ListingsURL: server.URL}, offerClient: market.New()}
	a.ui = overlay{visible: true, dpi: 96, search: s, box: rect{Right: width, Bottom: 850}}
	defer a.resetPrices()
	a.click(refreshLeft+12, 15)
	if a.cancelOffers == nil || a.prices.hover {
		t.Fatal("manual refresh needs no hover")
	}
	// Move a live request into a pin, then change the main search before the response arrives.
	p := &application{parent: a, hwnd: h, marketContext: a.marketContext, offerClient: a.offerClient, cfg: a.cfg, leagues: leaguePrefs{Selected: "Standard"}, ui: a.ui}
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
	if len(a.prices.hits) != 0 || len(p.prices.hits) != 1 || p.prices.hits[0].Amount != 1 {
		t.Fatal("wrong request owner")
	}
	p.click(refreshLeft+12, 15)
	p.click(refreshLeft+12, 15)
	if p.cancelOffers == nil || p.prices.hits[0].Amount != 1 {
		t.Fatal("lost prior rows during refresh")
	}
	next()
	if len(p.prices.hits) != 1 || p.prices.hits[0].Amount != 2 || calls.Load() != 2 || len(a.prices.hits) != 0 {
		t.Fatal("cache, duplicate or wrong window", calls.Load())
	}
	if got := a.offerCache[p.prices.link].Rows; len(got) != 1 || got[0].Amount != 2 {
		t.Fatal("stale cache")
	}
}

// Called with an actual GoOrb window on the interactive test desktop. No
// injected mouse input, network requests or clipboard access.
func checkPinnedWindows(t *testing.T) {
	t.Helper()
	u := &app.ui
	want, err := u.search.URL(app.leagueName())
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
	sendMessage.Call(p.hwnd, 0x201, 1, uintptr(p.ui.px(pinLeft+10))|uintptr(p.ui.px(15))<<16)
	got, err := u.search.URL(app.leagueName())
	if err != nil || got != want || len(app.pins) != 0 || len(app.prices.hits) != 10 || !u.visible {
		t.Fatal("unpin lost filters or rows", err)
	}
	app.present("Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 2/10")
	app.click(u.px(pinLeft+10), u.px(15))
	if len(app.pins) != 1 {
		t.Fatal("currency pin")
	}
	for h, c := range app.pins {
		updateWindow.Call(h)
		if c.ui.exchange != "Divine Orb" || c.ui.dc == 0 {
			t.Fatal("currency rendering")
		}
		c.closePin()
	}
}
