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
	a.prices.origin = point{100, int32(y)}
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
	if !u.search.Instant || a.prices.link != "" {
		t.Fatal("stale link after listing type change")
	}
	a.priceHover(110, y)
	a.startPrice()
	if !strings.Contains(a.prices.link, "securable") {
		t.Fatal("lack of instant buyout filter")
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
