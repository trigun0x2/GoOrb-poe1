package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestLeagueSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leagues.json")
	extra := []string{"Standard", "Custom"}
	a := application{leaguePath: path, cfg: config{Leagues: extra}, leagues: loadLeagues(path, extra)}
	if a.leagueName() == "" {
		t.Fatal("no offline league")
	}
	a.applyLeagues(leaguePrefs{Current: []string{"Season", "HC Season"}, Updated: time.Now(), Selected: "HC Season"})
	if !slices.Equal(a.leagueOptions(), []string{"Season", "HC Season", "Standard", "Hardcore", "Custom"}) {
		t.Fatal(a.leagueOptions())
	}
	a.leagues = loadLeagues(path, extra)
	if a.leagueName() != "HC Season" {
		t.Fatal(a.leagues)
	}
	ctx, cancel := context.WithCancel(t.Context())
	a.cancelPrice = cancel
	a.prices.link = "old"
	a.marketResult(marketResult{leagues: []string{"Next", "HC Next"}})
	if a.leagueName() != "Next" || a.prices.link != "" || ctx.Err() == nil {
		t.Fatal(a.leagues, a.prices, ctx.Err())
	}
	for _, name := range []string{"Standard", "Hardcore", "Custom"} {
		p := a.leagues
		p.Selected = name
		a.applyLeagues(p)
		a.marketResult(marketResult{leagues: []string{"New", "HC New"}})
		if loadLeagues(path, extra).Selected != name {
			t.Fatal(name)
		}
	}
	a.ui.search.Item = item.Item{Rarity: "Currency", Base: "Divine Orb"}
	if a.priceQuery() != (market.Query{}) {
		t.Fatal("custom league sent to Scout")
	}
	a.marketResult(marketResult{err: context.DeadlineExceeded})
	if !a.leagueOffline || a.leagueName() != "Custom" || !a.retryLeagues.After(time.Now()) {
		t.Fatal("offline fallback failed")
	}
	if err := os.WriteFile(path, []byte(`{"current":["bad/league"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !loadLeagues(path, extra).Updated.IsZero() {
		t.Fatal("corrupt cache")
	}
}

func TestDefaultSearchMode(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	path := filepath.Join(t.TempDir(), "leagues.json")
	for _, old := range []string{`{"current":["Season"]}`, `{"current":["Season"],"listingMode":"any"}`} {
		if err := os.WriteFile(path, []byte(old), 0600); err != nil {
			t.Fatal(err)
		}
		if prefs := loadLeagues(path, nil); prefs.Mode != trade.Online || prefs.Current[0] != "Season" {
			t.Fatal(prefs)
		}
	}
	a := application{leaguePath: path, leagues: loadLeagues(path, nil)}
	for _, mode := range []trade.ListingMode{trade.Instant, trade.Available, trade.Online} {
		prefs := a.leagues
		prefs.Mode = mode
		a.applyLeagues(prefs)
		if loadLeagues(path, nil).Mode != mode {
			t.Fatal("not saved", mode)
		}
		a.marketResult(marketResult{leagues: []string{"Next"}})
		a.leagues = loadLeagues(path, nil)
		if a.leagues.Mode != mode {
			t.Fatal("lost after league refresh", mode)
		}
		menu, _, err := createMenu.Call()
		if menu == 0 {
			t.Fatal(err)
		}
		defer destroyMenu.Call(menu)
		a.addModeMenu(menu)
		sub, _, _ := user.NewProc("GetSubMenu").Call(menu, 0)
		n, _, _ := user.NewProc("GetMenuItemCount").Call(sub)
		if n != 3 {
			t.Fatal("missing mode choices", n)
		}
		for i, m := range listingModes {
			id, _, _ := user.NewProc("GetMenuItemID").Call(sub, uintptr(i))
			flags, _, _ := user.NewProc("GetMenuState").Call(sub, uintptr(i), 0x400)
			if id != firstMode+uintptr(i) || (flags&8 != 0) != (m == mode) {
				t.Fatal(mode, m, id, flags)
			}
		}
	}
}

func TestHover(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Private hidden window for timers and invalidation. No keyboard, clipboard or network.
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(h)
	it, err := item.Parse(example)
	if err != nil {
		t.Fatal(err)
	}
	a := application{hwnd: h, leagues: leaguePrefs{Current: []string{"Season", "HC Season"}, Selected: "HC Season"}}
	u := &a.ui
	u.visible = true
	u.dpi = 96
	u.box = rect{Right: width, Bottom: 900}
	u.search = trade.New(it)
	u.arrangeFilters()
	y := u.tradeTop() + barHeight + 10
	a.priceHover(tradeLeft+10, u.tradeTop()+12)
	if a.prices.hover {
		t.Fatal("trade button triggered prices")
	}
	a.resetPrices()
	a.prices.hoverOrigin = point{100, int32(y)}
	a.priceHover(100, y)
	if a.prices.hover {
		t.Fatal("popup triggered hover")
	}
	a.priceHover(110, y)
	if !a.prices.hover || a.prices.link != "" || a.prices.loading {
		t.Fatal("early search")
	}
	a.priceHover(110, header)
	a.startPrice()
	if a.prices.link != "" {
		t.Fatal("hover was cancelled")
	}
	a.priceHover(110, y)
	a.startPrice()
	if !strings.Contains(a.prices.link, "/HC%20Season?q=") || a.prices.loading {
		t.Fatal("wrong league or rare sent to Scout")
	}
	a.priceHover(margin+10, u.tradeTop()+12)
	a.click(margin+10, u.tradeTop()+12)
	if u.search.Mode != trade.Instant || a.prices.link != "" {
		t.Fatal("stale link after listing type change")
	}
	a.priceHover(110, y)
	a.startPrice()
	if !strings.Contains(a.prices.link, "securable") {
		t.Fatal("lack of instant buyout filter")
	}
	a.leagues.Mode = trade.Instant
	for _, mode := range []trade.ListingMode{trade.Available, trade.Online, trade.Instant} {
		a.click(margin+10, u.tradeTop()+12)
		if u.search.Mode != mode || a.prices.link != "" || a.leagues.Mode != trade.Instant {
			t.Fatal("temporary mode change", u.search.Mode, a.prices.link, a.leagues.Mode)
		}
		a.priceHover(110, y)
		a.startPrice()
		if !strings.Contains(a.prices.link, string(mode)) {
			t.Fatal(mode, a.prices.link)
		}
	}
	old := a.prices.link
	a.priceHover(150, modeTop+1)
	a.click(modeLeft+modeWidth+5, modeTop+1)
	if a.prices.link != "" {
		t.Fatal("stale link after mode change")
	}
	a.priceHover(150, y)
	a.startPrice()
	if a.prices.link == old || a.prices.link == "" {
		t.Fatal("exact mode not applied")
	}
	a.resetPrices()
	u.search = trade.New(item.Item{Rarity: "Currency", Base: "Divine Orb"})
	q := a.priceQuery()
	a.quotes = map[market.Query]market.Quote{q: {Price: 15, Fetched: time.Now()}}
	a.priceHover(100, y)
	a.startPrice()
	if a.prices.loading || a.prices.quote.Price != 15 {
		t.Fatal("cache miss")
	}
	a.generation++
	a.marketResult(marketResult{query: q, quote: market.Quote{Price: 99}})
	if a.prices.quote.Price != 15 {
		t.Fatal("stale reply")
	}
	a.marketResult(marketResult{query: q, generation: a.generation, quote: market.Quote{Price: 18, Fetched: time.Now()}})
	if a.prices.quote.Price != 18 || a.quotes[q].Price != 18 {
		t.Fatal("quote not stored")
	}
	a.marketResult(marketResult{query: q, generation: a.generation, err: market.ErrNoPrice})
	a.resetPrices()
	a.priceHover(100, y)
	a.startPrice()
	if a.prices.quote.Price != 0 || a.prices.quote.Fetched.IsZero() || a.prices.loading {
		t.Fatal("missing price was not cached")
	}
	a.resetPrices()
}
