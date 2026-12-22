package desktop

import (
	"testing"
	"time"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestCacheSettings(t *testing.T) {
	a := application{configDir: t.TempDir(), offerClient: market.New()}
	a.leagues = config.LoadLeagues(a.leaguePath(), nil)
	a.settings.canvas.dpi = 96
	a.activateSetting(settingCache)
	d := a.settings.list
	if len(d.choices) != 4 {
		t.Fatal(d)
	}
	for i, entry := range cacheSettings {
		if d.choices[i].selected {
			t.Fatal("disabled by default", i)
		}
		a.settingsPointer(point{36, int32(d.top + d.rowHeight()*i + 15)}, true)
		saved := config.LoadLeagues(a.leaguePath(), nil)
		if saved.DisabledCaches != a.leagues.DisabledCaches || !*entry.flag(&saved.DisabledCaches) || !d.choices[i].selected {
			t.Fatal(i, saved)
		}
	}
	a.cacheOffers("one", market.Offers{Fetched: time.Now()})
	a.cacheQuote(market.Query{}, market.Quote{Fetched: time.Now()})
	if len(a.offerCache) != 0 || len(a.quotes) != 0 || a.prices.quote.Fetched.IsZero() {
		t.Fatal("unexpected reuse or missing visible quote")
	}
	a.settingsKey(vkSpace, false)
	if a.leagues.DisabledCaches.Exchange || !a.leagues.DisabledCaches.Scout {
		t.Fatal(a.leagues.DisabledCaches)
	}
	a.settingsKey(vkEscape, false)
	if a.settings.list != nil {
		t.Fatal("cache page still open")
	}
}

func TestPriceOrder(t *testing.T) {
	a := application{leagues: config.Leagues{Selected: "Standard"}}
	rows := []trade.Listing{{Amount: 425, Currency: "divine"}, {Amount: 439, Currency: "divine", Seller: "own"}, {Amount: 10, Currency: "exalted"}, {Amount: 435, Currency: "divine", Seller: "friend"}, {Amount: 435, Currency: "divine", Seller: "other"}}
	a.setHits(rows)
	hits := a.prices.hits
	if hits[1].Seller != "friend" || hits[2].Amount != 10 || hits[3].Seller != "other" || hits[4].Seller != "own" || rows[1].Amount != 439 {
		t.Fatal(hits, rows)
	}
	a.exchange.history = market.History{Hour: time.Now().UTC().Truncate(time.Hour).Add(-time.Hour), Rates: map[string]map[string][3]float64{"Standard": {"Metadata/Items/Currency/CurrencyModValues": {300}}}}
	a.setHits(rows)
	if a.prices.hits[0].Amount != 10 {
		t.Fatal("expected current exchange rate")
	}
	a.leagues.DisabledCaches.Exchange = true
	a.setHits(rows)
	if a.prices.hits[0].Amount != 425 {
		t.Fatal("used disabled exchange cache")
	}
}

func TestDisableExchangeReusesOnlyManualRates(t *testing.T) {
	a := application{leagues: config.Leagues{Selected: "Standard"}}
	e := &a.exchange
	e.init(t.TempDir())
	e.history.Hour = time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	e.retry = time.Now().Add(time.Minute)
	if err := e.book.Set("Standard", "Divine Orb", 0, true, "300", time.Now()); err != nil {
		t.Fatal(err)
	}
	a.startExchange(false)
	if e.history.Hour.IsZero() {
		t.Fatal("default should preserve current hour")
	}
	a.leagues.DisabledCaches.Exchange = true
	a.startExchange(false)
	if !e.history.Hour.IsZero() || len(e.book) == 0 || e.loading {
		t.Fatal("expected manual rate and retry protection only")
	}
}

func TestZeroRevivesSlider(t *testing.T) {
	s := trade.New(item.Item{Class: "Waystones", MapTier: 15, Waystone: []item.WaystoneProperty{{Name: "Revives Available", Value: 0}}})
	scale := scaleFor(s.Rows[1])
	if scale.low != 0 || scale.high <= 0 || scale.pixel(0) != sliderLeft {
		t.Fatal(scale)
	}
}
