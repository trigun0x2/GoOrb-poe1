package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"golang.org/x/sys/windows"
)

const (
	wmMarket    = 0x8004
	timerHover  = 2
	timerOffers = 3
	hoverDelay  = 400
	quoteTTL    = 5 * time.Minute
	leagueTTL   = 6 * time.Hour
)

type marketResult struct {
	history      *market.History
	offerSeq     uint64
	fetchCount   int
	offers       market.Offers
	importLeague string
	listings     []trade.Listing
	leagues      []string
	query        market.Query
	quote        market.Quote
	generation   uintptr
	err          error
}
type pricesPanel struct {
	offers                   market.Offers
	offerError               error
	offerStarted             time.Time
	fetchCount               int
	cached                   bool
	hits                     []trade.Listing
	unfiltered               float64
	scroll                   int
	filterError              string
	hover, loading           bool
	blockedHover, limitShown bool
	note, link               string
	quote                    market.Quote
	origin, hoverOrigin      point
	moved                    bool
}

// This is an explicit tray command. The normal price check never reads a trade response.
func (a *application) importListings() {
	if a.importing || a.demo || a.pending {
		return
	}
	seq, _, _ := clipboardSeq.Call()
	raw, err := readClipboard(a.hwnd, seq, (4<<20)+2, a.language())
	if err != nil {
		windows.MessageBox(0, wide(clipboardMessage(err, a.language())), wide("GoOrb"), 0x30)
		return
	}
	a.importing = true
	ctx, h, inbox, name := a.marketContext, a.hwnd, a.inbox, a.leagueName()
	go func() {
		rows, err := trade.ParseListings(raw, name)
		select {
		case inbox <- marketResult{importLeague: name, listings: rows, err: err}:
			postMessage.Call(h, wmMarket, 0, 0)
		case <-ctx.Done():
		}
	}()
}

func (a *application) priceQuery() market.Query {
	league := a.leagueName()
	s := &a.ui.search
	if a.demo || !a.leagues.public(league) || s.Item.Rarity == "Unique" && s.UniqueName() == "" {
		return market.Query{}
	}
	return market.Lookup(league, s.Item)
}

func (a *application) startMarket() func() {
	a.marketClient = market.New()
	a.exchange.init(a.leaguePath)
	if a.cfg.ListingsURL != "" {
		a.offerClient = market.New()
	}
	a.applyLimitExtra()
	if a.leaguePath != "" && !a.demo {
		dir := filepath.Dir(a.leaguePath)
		if a.offerClient != nil {
			a.offerClient.EnableLimitHistory(dir, a.cfg.ListingsURL)
		}
		a.exchange.client.EnableLimitHistory(dir, "currency-exchange/poe2")
	}
	a.inbox = make(chan marketResult, 4)
	ctx, stop := context.WithCancel(context.Background())
	a.marketContext = ctx
	a.refreshLeagues()
	return stop
}

// Workers return immutable results to the window thread. Never pass a Go
// pointer through a Windows message or wait on HTTP from the UI.
func (a *application) request(ctx context.Context, q market.Query) {
	client, h, inbox, generation := a.marketClient, a.hwnd, a.inbox, a.generation
	go func() {
		r := marketResult{query: q, generation: generation}
		if q == (market.Query{}) {
			r.leagues, r.err = client.Current(ctx)
		} else {
			r.quote, r.err = client.Price(ctx, q)
		}
		if ctx.Err() != nil {
			return
		}
		select {
		case inbox <- r:
			postMessage.Call(h, wmMarket, 0, 0)
		case <-ctx.Done():
		}
	}()
}
func (a *application) refreshLeagues() {
	if a.demo || a.refreshing || a.marketClient == nil || time.Now().Before(a.retryLeagues) {
		return
	}
	if age := time.Since(a.leagues.Updated); age >= 0 && age < leagueTTL {
		return
	}
	a.refreshing = true
	a.request(a.marketContext, market.Query{})
}
func (a *application) marketResult(r marketResult) {
	if r.history != nil {
		a.exchange.receive(*r.history, r.err)
		a.redrawExchange()
		return
	}
	if r.offerSeq != 0 {
		for _, pin := range a.pins {
			if pin.offerSeq == r.offerSeq {
				pin.receiveOffers(r)
				return
			}
		}
		a.receiveOffers(r)
		return
	}
	if r.importLeague != "" {
		a.importing = false
		if r.importLeague != a.leagueName() {
			return
		}
		if r.err != nil {
			windows.MessageBox(0, wide(a.language().Text(r.err.Error(), "Проверь JSON трейда. Нужны лоты с ценами для выбранной лиги, не более 100 записей и 2 МБ.")), wide("GoOrb"), 0x30)
			return
		}
		a.snapshot = r.listings
		a.clearOffers()
		a.redraw()
		windows.MessageBox(0, wide(fmt.Sprintf(a.language().Text("Imported %d priced listings for %s. Check an item and hover over the results to filter this snapshot.", "Загружено лотов с ценой — %d. Лига — %s. Проверь предмет и наведи курсор на список, чтобы применить фильтры."), len(r.listings), r.importLeague)), wide("GoOrb"), 0x40)
		return
	}
	if r.query == (market.Query{}) {
		a.refreshing = false
		a.leagueOffline = r.err != nil
		if r.err != nil {
			a.retryLeagues = time.Now().Add(5 * time.Minute)
			slog.Warn("league list unavailable", "error", r.err)
			return
		}
		p := a.leagues
		p.Current, p.Updated = r.leagues, time.Now()
		a.applyLeagues(p)
		return
	}
	if !a.ui.visible || r.generation != a.generation || r.query != a.priceQuery() {
		return
	}
	if a.cancelPrice != nil {
		a.cancelPrice()
		a.cancelPrice = nil
	}
	p := &a.prices
	p.loading = false
	switch {
	case errors.Is(r.err, market.ErrLimited):
		p.note = a.language().Text("Rate limited · try again later", "Лимит запросов · повтори позже")
	case errors.Is(r.err, market.ErrNoPrice):
		a.cacheQuote(r.query, market.Quote{Fetched: time.Now()})
	case r.err != nil:
		p.note = a.language().Text("PoE2Scout unavailable · hover again to retry", "PoE2Scout недоступен · наведи курсор снова")
	default:
		a.cacheQuote(r.query, r.quote)
	}
	a.redraw()
}

// Cache empty results too. A missing market price is not a request failure.
func (a *application) cacheQuote(q market.Query, quote market.Quote) {
	if a.quotes == nil || len(a.quotes) >= 100 {
		a.quotes = make(map[market.Query]market.Quote)
	}
	a.quotes[q] = quote
	a.prices.quote = quote
	a.prices.note = ""
}

func (a *application) resetPrices() {
	a.clearOffers()
	if a.prices.hover {
		killTimer.Call(a.hwnd, timerHover)
	}
	if a.cancelPrice != nil {
		a.cancelPrice()
		a.cancelPrice = nil
	}
	a.prices = pricesPanel{}
}

// Keep the panel's anchor and hover tracking when only the query changes.
func (a *application) resetQuery() {
	origin, hoverOrigin, moved := a.prices.origin, a.prices.hoverOrigin, a.prices.moved
	a.resetPrices()
	a.prices.origin, a.prices.hoverOrigin, a.prices.moved = origin, hoverOrigin, moved
}

func (a *application) priceHover(x, y int) {
	u := &a.ui
	if a.parent != nil || !u.visible || u.search.Item.Base == "" {
		return
	}
	u.compareHover = containsPoint(u.compareSide, point{int32(x + u.mainInset()), int32(y)})
	onLimits := u.limitBar > 0 && x >= 0 && x < u.px(width) && y >= u.px(u.height()-u.limitBar) && y < int(u.box.Bottom-u.box.Top)
	if u.limitSide != (rect{}) {
		onLimits = containsPoint(u.limitSide, point{int32(x + u.mainInset()), int32(y)})
	}
	if u.limitHover != onLimits {
		u.limitHover = onLimits
		u.limitOffset = 0
		a.redraw()
	}
	if u.exchange != "" {
		return
	}
	// Showing the popup under a stationary cursor can generate WM_MOUSEMOVE.
	if !a.prices.moved && x >= 0 && y >= 0 {
		if int32(x)+u.box.Left == a.prices.hoverOrigin.x && int32(y)+u.box.Top == a.prices.hoverOrigin.y {
			return
		}
		a.prices.moved = true
	}
	inside := !onLimits && x >= 0 && x < u.px(width) && y >= u.px(u.tradeTop()+barHeight) && y < int(u.box.Bottom-u.box.Top) && u.drag.row == nil
	if inside == a.prices.hover {
		return
	}
	a.prices.hover = inside
	if !inside {
		a.prices.blockedHover = false
		killTimer.Call(a.hwnd, timerHover)
	} else {
		a.showCachedOffers()
		a.prices.blockedHover = !a.offerLimit().Until.IsZero()
		if a.prices.link == "" || a.needsOffers() || (!a.prices.loading && a.priceQuery() != (market.Query{}) && time.Since(a.prices.quote.Fetched) >= quoteTTL) {
			setTimer.Call(a.hwnd, timerHover, hoverDelay, 0)
		}
	}
	a.redraw()
}
func (a *application) loadListings(refresh bool) {
	p := &a.prices
	p.filterError = ""
	link, err := a.ui.search.URL(a.leagueName())
	if err != nil {
		p.filterError = err.Error()
		return
	}
	p.link = link
	if a.remoteOffers() {
		if refresh {
			a.requestOffers(searchOnClick)
		} else if a.needsOffers() {
			a.requestOffers(searchOnHover)
		}
	} else {
		a.setHits(a.ui.search.Match(a.snapshot))
		p.scroll = 0
	}
}

func (a *application) startPrice() {
	killTimer.Call(a.hwnd, timerHover)
	p := &a.prices
	if !p.hover || !a.ui.visible || a.ui.drag.row != nil || a.ui.exchange != "" {
		return
	}
	defer a.redraw()
	if a.ui.edit != 0 {
		a.finishEdit(true)
		a.showCachedOffers()
	}
	a.loadListings(false)
	if p.filterError != "" {
		return
	}
	q := a.priceQuery()
	if q == (market.Query{}) || p.loading {
		return
	}
	if quote, ok := a.quotes[q]; ok && time.Since(quote.Fetched) < quoteTTL {
		p.quote = quote
		p.note = ""
	} else {
		p.loading = true
		p.note = a.language().Text("Loading PoE2Scout prices…", "Загрузка цен PoE2Scout…")
		p.quote = market.Quote{}
		ctx, cancel := context.WithCancel(a.marketContext)
		a.cancelPrice = cancel
		a.request(ctx, q)
	}
}
