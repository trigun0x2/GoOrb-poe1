package desktop

import (
	"runtime"
	"testing"
	"time"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/localfile"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestPinRate(t *testing.T) {
	for _, tc := range []struct {
		asset       string
		rates       [3]float64
		price, unit string
	}{
		{"Divine Orb", [3]float64{310.7, 100, 1}, "≈ 311", "Exalted Orb"},
		{"Exalted Orb", [3]float64{1, 0.25, 0.00003}, "≈ 4 for 1", "Chaos Orb"},
		{"Vaal Orb", [3]float64{0.12, 3.2, 0.00003}, "≈ 3", "Chaos Orb"},
		{"Mirror of Kalandra", [3]float64{0, 0, 210}, "≈ 210", "Divine Orb"},
		{"Chaos Orb", [3]float64{0, 1, 0}, "", ""},
		{"Vaal Orb", [3]float64{}, "", ""},
	} {
		var rates [3]market.Rate
		for i, v := range tc.rates {
			rates[i].Price = v
		}
		price, unit, manual := pinRate(tc.asset, rates, item.English)
		if price != tc.price || unit != tc.unit || manual {
			t.Errorf("%s %v returned %q %q", tc.asset, tc.rates, price, unit)
		}
	}
	root := &application{}
	root.exchange.book = market.Book{}
	p := &application{parent: root, ui: overlay{exchange: "Divine Orb"}}
	now := time.Now()
	for i, want := range []string{"390", "400"} {
		if err := root.exchange.book.Set(p.leagues.Name(), p.ui.exchange, 0, i == 1, want, now); err != nil {
			t.Fatal(err)
		}
		got, unit, manual := pinRate(p.ui.exchange, p.exchangeRates(i == 1, now), item.English)
		if got != want || unit != "Exalted Orb" || !manual {
			t.Fatal("wrong trade direction", got, unit)
		}
	}
}

func TestExchangeCells(t *testing.T) {
	for i := range market.Units {
		for _, buy := range []bool{false, true} {
			left, top := exchangeColumn(buy), exchangeBody+i*exchangeRow
			for _, p := range [][2]int{{left, top}, {left + exchangeFieldWidth - 1, top + exchangeRow - 1}} {
				if got, side, ok := exchangeCell(p[0], p[1]); !ok || got != i || side != buy {
					t.Fatal(p, got, side)
				}
			}
		}
	}
	for _, p := range [][2]int{{exchangeField - 1, exchangeBody}, {width - margin, exchangeBody}, {exchangeField, exchangeBody - 1}, {exchangeField, exchangeFoot}} {
		if _, _, ok := exchangeCell(p[0], p[1]); ok {
			t.Fatal(p)
		}
	}
}

func TestExchangeOverlay(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := application{leagues: config.Leagues{Selected: "Conquerors of Wraeclast"}}
	dir := t.TempDir()
	e, u := &a.exchange, &a.ui
	e.init(dir)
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
	if err := e.book.Set(a.leagues.Name(), u.exchange, 0, true, "1 : 321", time.Now()); err != nil {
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
	if err := localfile.WriteJSON(e.path, e.book); err != nil {
		t.Fatal(err)
	}
	var saved exchangePanel
	saved.init(dir)
	row := saved.history.Compare(saved.book, a.leagues.Name(), u.exchange, 1, true, time.Now())[0]
	if row.ManualAt.IsZero() || row.Price != 321 {
		t.Fatal(row)
	}
	if row = saved.history.Compare(saved.book, "Standard", u.exchange, 1, true, time.Now())[0]; row.Price != 0 {
		t.Fatal("wrong league")
	}
}
