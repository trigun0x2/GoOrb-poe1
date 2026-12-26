package desktop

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

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestLeagueSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leagues.json")
	extra := []string{"Standard", "Custom"}
	a := application{configDir: filepath.Dir(path), cfg: config.Config{Leagues: extra}, leagues: config.LoadLeagues(path, extra)}
	if a.leagues.Name() == "" {
		t.Fatal("no offline league")
	}
	a.applyLeagues(config.Leagues{Current: []string{"Season", "HC Season"}, Updated: time.Now(), Selected: "HC Season"})
	if !slices.Equal(a.leagues.Options(a.cfg.Leagues), []string{"Season", "HC Season", "Standard", "Hardcore", "Custom"}) {
		t.Fatal(a.leagues.Options(a.cfg.Leagues))
	}
	a.leagues = config.LoadLeagues(path, extra)
	if a.leagues.Name() != "HC Season" {
		t.Fatal(a.leagues)
	}
	ctx, cancel := context.WithCancel(t.Context())
	a.cancelPrice = cancel
	a.prices.link = "old"
	a.marketResult(marketResult{leagues: []string{"Next", "HC Next"}})
	if a.leagues.Name() != "Next" || a.prices.link != "" || ctx.Err() == nil {
		t.Fatal(a.leagues, a.prices, ctx.Err())
	}
	for _, name := range []string{"Standard", "Hardcore", "Custom"} {
		p := a.leagues
		p.Selected = name
		a.applyLeagues(p)
		a.marketResult(marketResult{leagues: []string{"New", "HC New"}})
		if config.LoadLeagues(path, extra).Selected != name {
			t.Fatal(name)
		}
	}
	a.ui.search.Item = item.Item{Rarity: "Currency", Base: "Divine Orb"}
	if a.priceQuery() != (market.Query{}) {
		t.Fatal("custom league sent to poe.ninja")
	}
	a.marketResult(marketResult{err: context.DeadlineExceeded})
	if !a.leagueOffline || a.leagues.Name() != "Custom" || !a.retryLeagues.After(time.Now()) {
		t.Fatal("offline fallback failed")
	}
	if err := os.WriteFile(path, []byte(`{"current":["bad/league"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !config.LoadLeagues(path, extra).Updated.IsZero() {
		t.Fatal("corrupt cache")
	}
}

func TestLeagueMenu(t *testing.T) {
	a := application{leagueOffline: true, leagues: config.Leagues{Selected: "Hardcore"}}
	a.openList(settingLeague, -1)
	d := a.settings.list
	// The private league entry comes first and the status last.
	if len(d.choices) != len(d.names)+2 || d.choices[0].id != privateLeagueMenu || !d.choices[len(d.names)+1].disabled {
		t.Fatal("missing offline status")
	}
	for i, name := range d.names {
		c := d.choices[i+1]
		if c.id != firstLeague+uintptr(i) || c.selected != (name == "Hardcore") || c.label != name {
			t.Fatal(name, c)
		}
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
		if prefs := config.LoadLeagues(path, nil); prefs.Mode != trade.Online || prefs.Current[0] != "Season" {
			t.Fatal(prefs)
		}
	}
	a := application{configDir: filepath.Dir(path), leagues: config.LoadLeagues(path, nil)}
	for _, mode := range []trade.ListingMode{trade.Instant, trade.Available, trade.Online} {
		prefs := a.leagues
		prefs.Mode = mode
		a.applyLeagues(prefs)
		if config.LoadLeagues(path, nil).Mode != mode {
			t.Fatal("not saved", mode)
		}
		a.marketResult(marketResult{leagues: []string{"Next"}})
		a.leagues = config.LoadLeagues(path, nil)
		if a.leagues.Mode != mode {
			t.Fatal("lost after league refresh", mode)
		}
		a.openList(settingMode, -1)
		choices := a.settings.list.choices
		if len(choices) != 3 {
			t.Fatal("missing mode choices")
		}
		for i, m := range listingModes {
			c := choices[i]
			if c.id != firstMode+uintptr(i) || c.selected != (m == mode) {
				t.Fatal(mode, m, c)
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
	it, err := item.Parse(item.Example)
	if err != nil {
		t.Fatal(err)
	}
	a := application{hwnd: h, leagues: config.Leagues{Current: []string{"Season", "HC Season"}, Selected: "HC Season"}}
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
		t.Fatal("wrong league or rare sent to poe.ninja")
	}
	a.priceHover(margin+10, u.tradeTop()+12)
	choosePriceOption(t, &a, listingMenu, 1)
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
		choosePriceOption(t, &a, listingMenu, slices.Index(listingModes[:], mode))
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
	a.click(modeLeft+3*modeWidth+5, modeTop+1)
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

func TestOverlayLeaguePicker(t *testing.T) {
	for _, dpi := range []int{96, 120, 144, 192} {
		a := application{configDir: t.TempDir(), leagues: config.Leagues{Selected: "Standard", Current: []string{"Season", "HC Season"}, Updated: time.Now()}}
		u := &a.ui
		u.visible, u.dpi = true, dpi
		u.box = rect{Bottom: int32(u.px(800))}
		u.search = trade.New(item.Item{Base: "Ruby Ring", Class: "Rings", Rarity: "Rare"})
		u.search.PriceCurrency = "divine"
		a.prices.link = "old"
		choosePriceOption(t, &a, leagueMenu, 1)
		if config.LoadLeagues(a.leaguePath(), nil).Name() != "HC Season" || a.prices.link != "" || u.search.PriceCurrency != "divine" {
			t.Fatal("league selection was not saved or changed filters")
		}
		u.exchange = "Divine Orb"
		choosePriceOption(t, &a, leagueMenu, 2)
		if a.leagues.Name() != "Standard" {
			t.Fatal("exchange league")
		}
		a.click(u.px(200), u.px(15))
		a.marketResult(marketResult{leagues: []string{"Next"}})
		if u.menu != noMenu {
			t.Fatal("stale league list after refresh")
		}
	}
}
