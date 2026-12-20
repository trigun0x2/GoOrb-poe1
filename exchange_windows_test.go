package main

import (
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestExchangeOverlay(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := application{leagues: leaguePrefs{Selected: "Conquerors of Wraeclast"}}
	path := filepath.Join(t.TempDir(), "leagues.json")
	e, u := &a.exchange, &a.ui
	e.init(path)
	it, err := item.Parse("Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 2/10")
	if err != nil {
		t.Fatal(err)
	}
	u.exchange = market.ExchangeItem(it)
	u.search = trade.New(it)
	u.visible = true
	defer u.release()
	for _, area := range []rect{{Right: 640, Bottom: 480}, {Right: 1920, Bottom: 1080}, {Left: -1280, Right: 0, Bottom: 720}} {
		for _, dpi := range []int{96, 120, 144, 192} {
			p := point{area.Right - 5, area.Bottom - 5}
			u.layout(p, area, dpi)
			if u.box.Left < area.Left || u.box.Right > area.Right || u.box.Top < area.Top || u.box.Bottom > area.Bottom || u.height() < exchangeHeight-1 {
				t.Fatal(u.box, u.height(), dpi)
			}
		}
	}
	u.layout(point{100, 100}, rect{Right: 1920, Bottom: 1080}, 96)
	e.history.Hour = time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	a.startExchange(false)
	a.priceHover(50, 400)
	if e.loading || a.prices.hover || u.exchange != "Divine Orb" {
		t.Fatal("unexpected listing or hourly request")
	}
	if u.box.Left != 666 || u.height() != exchangeHeight {
		t.Fatal("exchange placement", u.box)
	}
	if err := e.book.Set(a.leagueName(), u.exchange, 0, true, "1 : 321", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := a.exchangeRates(true, time.Now())[0]; got.Price != 321 || got.Equivalent != 321 {
		t.Fatal(got)
	}
	u.exchange = "Exalted Orb"
	if got := a.exchangeRates(false, time.Now())[2]; got.Price != 1.0/321 {
		t.Fatal(got)
	}
	u.exchange = "Divine Orb"
	if err := saveJSON(e.path, e.book); err != nil {
		t.Fatal(err)
	}
	var saved exchangePanel
	saved.init(path)
	row := saved.history.Compare(saved.book, a.leagueName(), u.exchange, 1, true, time.Now())[0]
	if row.ManualAt.IsZero() || row.Price != 321 {
		t.Fatal(row)
	}
	if row = saved.history.Compare(saved.book, "Standard", u.exchange, 1, true, time.Now())[0]; row.Price != 0 {
		t.Fatal("wrong league")
	}
}
