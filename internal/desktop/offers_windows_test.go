package desktop

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

var liveTrade = flag.Bool("live-trade", false, "Check one official trade search during a dev restart")

func TestLiveTradeAny(t *testing.T) {
	if !*liveTrade {
		t.Skip("use dev.ps1 run -CheckTrade")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "GoOrb")
	cfg, err := config.Load(filepath.Join(dir, "config.json"))
	if err != nil || cfg.ListingsURL != market.TradeURL {
		t.Fatal("official trade source unavailable")
	}
	leagues := config.LoadLeagues(filepath.Join(dir, "leagues.json"), cfg.Leagues)
	client := market.New()
	client.SetLimitExtra(leagues.LimitExtra())
	client.EnableLimitHistory(dir, cfg.ListingsURL)
	if gate := client.SearchLimit(); !gate.Until.IsZero() {
		t.Fatalf("trade paused until %v, no request sent", gate.Until)
	}
	it := item.Item{Class: "Crossbows", Base: "Infernal Crossbow", Rarity: "Rare"}
	it.Mods = []item.Mod{it.ParseMod("+3 to Level of all Attack Skills", item.Mod{Kind: "crafted"})}
	s := trade.New(it)
	r := &s.Rows[0]
	r.ToggleSource()
	if r.FilterSource() != "any" || r.Min != "3" {
		t.Fatal("unexpected test filter")
	}
	payload, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	page, err := client.SearchOffers(ctx, cfg.ListingsURL, leagues.Name(), payload, func(req market.OfferRequest) {
		t.Logf("search=%t fetch=%t", req.Endpoint == market.RateSearch, req.Endpoint == market.RateFetch)
	})
	if err != nil {
		t.Fatalf("trade check failed: %T", err)
	}
	if len(page.Rows) == 0 {
		t.Fatal("no priced listings to verify")
	}
	for i, lot := range page.Rows {
		if v, ok := lot.Roll(*r); !ok || v < 3 {
			t.Fatalf("listing %d: matching roll missing or below 3", i+1)
		}
	}
	t.Logf("checked %d listings", len(page.Rows))
}

func TestRefreshKeepsPendingFetchAndVisiblePrices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = io.WriteString(w, `{"id":"tok","result":["one"]}`)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	a := application{offerClient: market.New()}
	o, err := a.offerClient.RefreshOffers(t.Context(), server.URL, "Standard", []byte("{}"), nil)
	if err == nil || !o.Pending() {
		t.Fatal("expected interrupted fetch", err)
	}
	p := &a.prices
	old := time.Now().Add(-time.Minute)
	p.hits = []trade.Listing{{Seller: "old"}}
	p.offers = market.Offers{Rows: p.hits, Fetched: old}
	a.finishOffers(marketResult{offers: o, err: err})
	if !a.needsOffers() || !p.nextOffers().Pending() || p.offers.Fetched != old || len(p.hits) != 1 {
		t.Fatal("refresh lost its pending fetch or changed visible prices")
	}
	p.pendingFetch.Fetched = time.Now().Add(-market.OfferTTL)
	if p.nextOffers().Pending() {
		t.Fatal("expired search reused")
	}
	a.finishOffers(marketResult{offers: o, err: err})
	a.clearOffers()
	if p.nextOffers().Pending() {
		t.Fatal("filter change retained pending search")
	}
}

func TestPinsCannotRollBackCachedPages(t *testing.T) {
	var a application
	now := time.Now()
	for _, n := range []int{10, 30, 20} {
		a.cacheOffers("same", market.Offers{Fetched: now, Rows: make([]trade.Listing, n)})
	}
	if n := len(a.offerCache["same"].Rows); n != 30 {
		t.Fatal("cached rows", n)
	}
	a.cacheOffers("same", market.Offers{Fetched: now.Add(time.Second)})
	if len(a.offerCache["same"].Rows) != 0 {
		t.Fatal("new empty search ignored")
	}
}

func TestLocalRangeReusesLoadedOffers(t *testing.T) {
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nAudit\nGold Ring\n--------\n{ Prefix Modifier }\nGain Guard equal to 40% of Current Runic Ward for 5 seconds when Effect ends")
	if err != nil {
		t.Fatal(err)
	}
	a := application{offerClient: market.New(), leagues: config.Leagues{Selected: "Standard"}}
	s := &a.ui.search
	*s = trade.New(it)
	s.SetBounds(trade.BoundExact)
	var guard *trade.Row
	for i := range s.Rows {
		if r := &s.Rows[i]; r.Local() && r.Original() == 40 {
			guard = r
		}
	}
	if guard == nil {
		t.Fatal("missing Guard percentage")
	}
	guard.Enabled = true
	link, err := s.URL(a.leagues.Name())
	if err != nil {
		t.Fatal(err)
	}
	var details trade.OfferDetails
	details.Account.Name, details.Price.Currency, details.Price.Amount = "seller", "divine", 1
	lot, ok := details.OnlineOffer([]byte(`{"explicitMods":[{"hash":"stat.explicit.stat_3069759106","description":"Gain Guard equal to 30% of Current Runic Ward for 5 seconds when Effect ends"}]}`), "Standard")
	if !ok {
		t.Fatal("invalid offer")
	}
	a.offerCache = map[string]market.Offers{link: {Fetched: time.Now(), Rows: []trade.Listing{lot}}}
	for i, minValue := range []string{"40", "30"} {
		a.clearOffers()
		guard.Min = minValue
		a.showCachedOffers()
		if !a.prices.cached || a.needsOffers() || len(a.prices.hits) != i {
			t.Fatalf("min %s: cached=%v hits=%d", minValue, a.prices.cached, len(a.prices.hits))
		}
	}
}

func TestListingSourceOnStartup(t *testing.T) {
	const official = "https://www.pathofexile.com/api/trade2"
	for _, tc := range []struct{ name, data, want string }{
		{"fresh", "", official},
		{"upgrade", `{"hotkey":"Ctrl+G","leagues":["Standard","Hardcore"]}`, official},
		{"custom", `{"listingsURL":"https://trade.example/api"}`, "https://trade.example/api"},
		{"disabled", `{"listingsURL":""}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			if tc.data != "" {
				if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := config.Load(path)
			if err != nil || cfg.ListingsURL != tc.want {
				t.Fatal(cfg, err)
			}
			if data, err := os.ReadFile(path); err != nil || tc.data != "" && string(data) != tc.data {
				t.Fatal("unexpected config change", string(data), err)
			}
			// A fresh league cache keeps this startup check offline.
			a := application{cfg: cfg, configDir: dir, leagues: config.Leagues{Updated: time.Now()}}
			stop := a.startMarket()
			defer stop()
			if a.remoteOffers() != (tc.want != "") || a.cancelOffers != nil {
				t.Fatal(a.listingStatus())
			}
			if status := a.listingStatus(); tc.want == official && (status.badge != "Ready" || !strings.Contains(status.hint, "pathofexile.com")) {
				t.Fatal(status)
			}
			a.demo = true
			if a.remoteOffers() {
				t.Fatal("demo must stay offline")
			}
		})
	}
}

func TestListingStatus(t *testing.T) {
	a := application{clientLanguage: item.Russian}
	a.prices.hover = true
	a.prices.loading = true // PoE2Scout is independent of the listing source.
	if s := a.listingStatus(); s.badge != "Поиск выключен" || s.color != listingAmber {
		t.Fatal(s)
	}
	a.offerClient = market.New()
	a.prices.link = "test"
	a.prices.offers.Fetched = time.Now()
	if s := a.listingStatus(); s.badge != "Нет лотов" {
		t.Fatal(s)
	}
	for err, want := range map[error]string{market.ErrDenied: "Нет доступа", market.ErrLimited: "Повторить"} {
		a.prices.offerError = err
		if s := a.listingStatus(); s.badge != want {
			t.Fatal(s)
		}
	}
	a.clearOffers()
	a.prices.hover = false
	if s := a.listingStatus(); s.badge != "Готов к поиску" {
		t.Fatal(s)
	}
}

func TestOfferProgress(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(h)
	start := time.Now()
	a := application{hwnd: h, clientLanguage: item.Russian, offerSeq: 11, cancelOffers: func() {}}
	a.ui.visible = true
	a.prices.offerStarted = start.Add(-time.Second)
	if s := a.offerProgress(start); s.badge != "В очереди · 1,0 с" || strings.Contains(s.title, "POST") {
		t.Fatal(s)
	}
	req := market.OfferRequest{Endpoint: market.RateSearch, Host: "trade.example", Started: start}
	a.receiveOffers(marketResult{offerSeq: 10, request: req})
	if !a.prices.request.Started.IsZero() {
		t.Fatal("stale progress reached another item")
	}
	a.receiveOffers(marketResult{offerSeq: 11, request: req})
	if s := a.offerProgress(start.Add(3 * time.Second)); s.color != listingAmber || s.badge != "Поиск · 3,0 с" {
		t.Fatal(s)
	}
	req.Endpoint, req.Count, req.Started = market.RateFetch, 4, start.Add(3200*time.Millisecond)
	a.receiveOffers(marketResult{offerSeq: 11, request: req})
	s := a.offerProgress(start.Add(3400 * time.Millisecond))
	if s.color != listingBlue || s.badge != "Загрузка · 0,2 с" || !strings.Contains(s.hint, "Поиск · 3,2 с") {
		t.Fatal(s)
	}
	a.offerClient = market.New()
	a.receiveOffers(marketResult{offerSeq: 11, err: context.DeadlineExceeded})
	if s := a.listingStatus(); s.badge != "Тайм-аут" || s.title != "GET /fetch · trade.example" {
		t.Fatal(s)
	}
}

func TestSearchPauseAcrossWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(h)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.Header().Set("X-Rate-Limit-Rules", "Ip")
			w.Header().Set("X-Rate-Limit-Ip", "5:10:30")
			w.Header().Set("X-Rate-Limit-Ip-State", "4:10:0")
			if _, err := io.WriteString(w, `{"result":[]}`); err != nil {
				t.Error(err)
			}
		case 2:
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(429)
		default:
			t.Error("extra trade request")
		}
	}))
	defer server.Close()
	it, e := item.Parse(item.Example)
	if e != nil {
		t.Fatal(e)
	}
	a := application{hwnd: h, cfg: config.Config{ListingsURL: server.URL}, offerClient: market.New(), marketContext: t.Context(), inbox: make(chan marketResult, 4), leagues: config.Leagues{Selected: "Standard"}}
	defer a.resetPrices()
	a.ui = overlay{visible: true, canvas: canvas{dpi: 96}, box: rect{Right: width, Bottom: 850}, search: trade.New(it), limitBar: limitBarHeight}
	a.ui.arrangeFilters()
	if _, e = a.offerClient.SearchOffers(t.Context(), server.URL, "Standard", nil, nil); e != nil {
		t.Fatal(e)
	}
	y := a.ui.tradeTop() + barHeight + 10
	a.priceHover(100, y)
	a.startPrice()
	if !a.prices.blockedHover || a.cancelOffers != nil || calls.Load() != 1 || a.listingStatus().color != listingAmber {
		t.Fatal("automatic search consumed last slot", a.listingStatus(), calls.Load())
	}
	pin := application{parent: &a, hwnd: h, cfg: a.cfg, leagues: a.leagues, ui: a.ui, offerClient: a.offerClient, marketContext: t.Context()}
	pin.loadListings(false)
	pin.prices.hits = []trade.Listing{{Seller: "Cached"}}
	a.click(width-50, y)
	a.refreshPrices()
	pin.refreshPrices()
	if a.cancelOffers != nil || pin.cancelOffers != nil || calls.Load() != 1 || len(pin.prices.hits) != 1 || pin.listingStatus().color != listingAmber {
		t.Fatal("manual refresh bypassed cooldown or lost cached rows", calls.Load())
	}
	// Simulate countdown expiry before a queued hover timer fires.
	a.offerClient = market.New()
	a.startPrice()
	if !a.prices.blockedHover || a.cancelOffers != nil || a.listingStatus().badge != "Ready" {
		t.Fatal("stationary cursor replayed a search", a.listingStatus())
	}
	a.priceHover(-1, -1)
	if a.prices.blockedHover {
		t.Fatal("leaving did not reset the hover")
	}
	a.priceHover(100, y)
	a.startPrice()
	select {
	case r := <-a.inbox:
		if r.request.Started.IsZero() || r.request.Endpoint != market.RateSearch {
			t.Fatal("missing search progress", r)
		}
		a.marketResult(r)
	case <-time.After(4 * time.Second):
		t.Fatal("no search progress")
	}
	select {
	case r := <-a.inbox:
		if r.err != market.ErrLimited {
			t.Fatal(r.err)
		}
		a.marketResult(r)
	case <-time.After(4 * time.Second):
		t.Fatal("fresh hover did not start a search")
	}
	pin.offerClient = a.offerClient
	a.refreshPrices()
	pin.refreshPrices()
	if a.cancelOffers != nil || pin.cancelOffers != nil || a.listingStatus().color != red || pin.listingStatus().color != red || calls.Load() != 2 {
		t.Fatal("manual refresh bypassed server cooldown", calls.Load())
	}
	a.offerClient = nil
	if a.offerLimit() != (market.SearchLimit{}) {
		t.Fatal("disabled search should not show a cooldown")
	}
}

func TestListingsHoverEndToEnd(t *testing.T) {
	testListingsStart(t, false)
}

func TestListingsInstaEndToEnd(t *testing.T) {
	testListingsStart(t, true)
}

func TestIndependentListingCaches(t *testing.T) {
	for _, tc := range []struct {
		searchOff, fetchOff   bool
		wantSearch, wantFetch int32
	}{{false, false, 1, 1}, {true, false, 2, 1}, {false, true, 1, 2}, {true, true, 2, 2}} {
		t.Run(fmt.Sprintf("searchOff=%t/fetchOff=%t", tc.searchOff, tc.fetchOff), func(t *testing.T) {
			var searches, fetches atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Rate-Limit-Rules", "Ip")
				w.Header().Set("X-Rate-Limit-Ip", "10:10:30")
				w.Header().Set("X-Rate-Limit-Ip-State", "1:10:0")
				if r.Method == http.MethodPost {
					searches.Add(1)
					_, _ = io.WriteString(w, `{"id":"q","result":["one"]}`)
					return
				}
				_, _ = fmt.Fprintf(w, `{"result":[{"id":"one","listing":{"account":{"name":"Fixture"},"price":{"amount":%d,"currency":"divine"}}}]}`, fetches.Add(1))
			}))
			defer server.Close()
			a := application{hwnd: listingTestWindow(t), cfg: config.Config{ListingsURL: server.URL}, offerClient: market.New(), marketContext: t.Context(), inbox: make(chan marketResult, 4)}
			a.applyLeagues(config.Leagues{Selected: "Standard", DisabledCaches: config.DisabledCaches{Search: tc.searchOff, Fetch: tc.fetchOff}})
			it, err := item.Parse(item.Example)
			if err != nil {
				t.Fatal(err)
			}
			a.ui = overlay{visible: true, canvas: canvas{dpi: 96}, search: trade.New(it)}
			defer a.resetPrices()
			waitForPrices := func() {
				t.Helper()
				for a.cancelOffers != nil {
					select {
					case r := <-a.inbox:
						if r.err != nil {
							t.Fatal(r.err)
						}
						a.marketResult(r)
					case <-time.After(5 * time.Second):
						t.Fatal("listing timeout")
					}
				}
			}
			for range 2 {
				a.resetPrices()
				a.beginPrice()
				waitForPrices()
				a.beginPrice()
				if a.cancelOffers != nil || len(a.prices.hits) != 1 {
					t.Fatal("repeated hover or missing price")
				}
			}
			if searches.Load() != tc.wantSearch || fetches.Load() != tc.wantFetch || a.prices.hits[0].Amount != float64(tc.wantFetch) {
				t.Fatal(searches.Load(), fetches.Load(), a.prices.hits)
			}
			if !tc.searchOff && tc.fetchOff {
				if !a.prices.offers.PriceTime().After(a.prices.offers.Fetched) {
					t.Fatal("fresh price labelled with old search time")
				}
				a.resetPrices()
				a.showCachedOffers()
				a.refreshPrices()
				waitForPrices()
				if searches.Load() != 2 || fetches.Load() != 3 {
					t.Fatal("manual refresh reused search IDs", searches.Load(), fetches.Load())
				}
			}
		})
	}
}

func listingTestWindow(t *testing.T) uintptr {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() { destroyWindow.Call(h) })
	return h
}

func testListingsStart(t *testing.T, instant bool) {
	h := listingTestWindow(t)
	var calls, connections atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Rate-Limit-Rules", "Ip")
		w.Header().Set("X-Rate-Limit-Ip", "10:10:30")
		w.Header().Set("X-Rate-Limit-Ip-State", "1:10:0")
		if len(r.Cookies()) != 0 || r.Header.Get("Authorization") != "" {
			t.Error("unexpected credentials")
		}
		switch n := calls.Add(1); n {
		case 1:
			b, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || r.URL.Path != "/api/trade2/search/poe2/HC Season" || !strings.Contains(string(b), `"min":100`) || !strings.Contains(string(b), `"price":"asc"`) || strings.Contains(string(b), "Private Name") {
				t.Errorf("%v %s", r.URL, b)
			}
			if _, err := io.WriteString(w, `{"id":"a+b/c=","result":["1","2","3","4","5","6","7","8","9","10","11"]}`); err != nil {
				t.Error(err)
			}
		case 2, 3:
			ids := "1,2,3,4,5,6,7,8,9,10"
			if n == 3 {
				ids = "11"
			}
			if r.Method != "GET" || r.URL.Path != "/api/trade2/fetch/"+ids || r.URL.Query().Get("query") != "a+b/c=" || r.URL.Query().Get("realm") != "poe2" {
				t.Errorf("fetch %s", r.URL)
			}
			rows := strings.Split(ids, ",")
			for i, id := range rows {
				rows[i] = fmt.Sprintf(`{"id":"%s","listing":{"price":{"amount":%s,"currency":"exalted"},"indexed":"2026-01-01T10:00:00Z","account":{"name":"Fixture%s"}}}`, id, id, id)
			}
			if n == 2 {
				rows[0], rows[1] = rows[1], rows[0]
			}
			if _, err := fmt.Fprintf(w, `{"result":[%s]}`, strings.Join(rows, ",")); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected request %d", n)
		}
	}))
	server.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			connections.Add(1)
		}
	}
	server.Start()
	defer server.Close()
	it, e := item.Parse("Item Class: Rings\nRarity: Rare\nPrivate Name\nRuby Ring\n--------\n+100(80-120) to maximum Life")
	if e != nil {
		t.Fatal(e)
	}
	a := application{hwnd: h, cfg: config.Config{ListingsURL: server.URL + "/api/trade2"}, offerClient: market.New(), marketContext: t.Context(), inbox: make(chan marketResult, 4), leagues: config.Leagues{Selected: "HC Season"}}
	defer a.resetPrices()
	a.ui = overlay{visible: true, canvas: canvas{dpi: 96}, box: rect{Right: width, Bottom: 850}, search: trade.New(it)}
	a.ui.arrangeFilters()
	y := a.ui.tradeTop() + barHeight + 10
	receive := func() {
		t.Helper()
		select {
		case r := <-a.inbox:
			if r.err != nil {
				t.Fatal(r.err)
			}
			a.marketResult(r)
		case <-time.After(4 * time.Second):
			t.Fatal("no reply")
		}
	}
	a.priceHover(100, y)
	a.priceHover(100, header)
	a.startPrice()
	if calls.Load() != 0 || a.cancelOffers != nil {
		t.Fatal("short hover made request")
	}
	if instant {
		a.beginPrice()
		if a.prices.hover || a.cancelOffers == nil {
			t.Fatal("expected search without hover")
		}
		a.priceHover(100, y)
	} else {
		a.priceHover(100, y)
		if s := a.listingStatus(); s.badge != "Starting soon" {
			t.Fatal(s)
		}
		a.startPrice()
	}
	a.startPrice()
	if s := a.listingStatus(); !strings.HasPrefix(s.badge, "Queued ·") {
		t.Fatal(s)
	}
	receive()
	if s := a.listingStatus(); !strings.HasPrefix(s.badge, "Searching ·") || s.title != "POST /search · "+server.Listener.Addr().String() {
		t.Fatal(s)
	}
	receive()
	if s := a.listingStatus(); a.prices.request.Count != 10 || !strings.HasPrefix(s.badge, "Loading ·") || s.title != "GET /fetch · "+server.Listener.Addr().String() {
		t.Fatal(s)
	}
	receive()
	if s := a.listingStatus(); s.badge != "Loaded · 10" {
		t.Fatal(s)
	}
	if len(a.prices.hits) != 10 || calls.Load() != 2 || a.prices.hits[0].Seller != "Fixture1" || a.prices.hits[0].Indexed.IsZero() {
		t.Fatal(a.prices.hits, calls.Load())
	}
	old := a.offerSeq
	a.scroll(-1)
	receive()
	if s := a.listingStatus(); a.prices.request.Count != 1 || !strings.HasPrefix(s.badge, "Loading ·") || a.prices.searchTime != 0 {
		t.Fatal(s)
	}
	receive()
	if len(a.prices.hits) != 11 || calls.Load() != 3 || connections.Load() != 1 {
		t.Fatal(len(a.prices.hits), calls.Load(), connections.Load())
	}
	a.resetPrices()
	if instant {
		a.beginPrice()
	} else {
		a.priceHover(100, y)
	}
	if s := a.listingStatus(); s.badge != "Cached · 11" {
		t.Fatal(s)
	}
	if len(a.prices.hits) != 11 {
		t.Fatal("no immediate cached rows")
	}
	a.startPrice()
	if a.cancelOffers != nil || calls.Load() != 3 {
		t.Fatal("cache miss")
	}
	a.priceHover(100, header)
	a.click(margin+1, header+1)
	a.priceHover(100, y)
	if len(a.prices.hits) != 0 || !a.needsOffers() {
		t.Fatal("filters reused stale hits")
	}
	a.startPrice()
	if a.cancelOffers == nil {
		t.Fatal("no request after filter change")
	}
	a.marketResult(marketResult{offerSeq: old, offers: market.Offers{Rows: []trade.Listing{{Seller: "Stale"}}}})
	if len(a.prices.hits) != 0 {
		t.Fatal("stale response displayed")
	}
	a.resetPrices()
	if a.cancelOffers != nil {
		t.Fatal("worker not cancelled")
	}
	a.demo = true
	if a.remoteOffers() {
		t.Fatal("demo should disable remote offers")
	}
}
