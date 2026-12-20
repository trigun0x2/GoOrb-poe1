package main

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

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

func TestRateDisplayPreferenceAndLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	path := filepath.Join(t.TempDir(), "leagues.json")
	a := application{leaguePath: path, leagues: loadLeagues(path, nil)}
	if a.leagues.ShowRateLimit {
		t.Fatal("display should be opt-in")
	}
	p := a.leagues
	p.ShowRateLimit = true
	a.applyLeagues(p)
	a.marketResult(marketResult{leagues: []string{"Next"}})
	if !loadLeagues(path, nil).ShowRateLimit {
		t.Fatal("rate display lost after league refresh")
	}
	u := &a.ui
	defer u.release()
	it, err := item.Parse(example)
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
