package desktop

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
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
	history    *market.History
	offerSeq   uint64
	request    market.OfferRequest
	offers     market.Offers
	leagues    []string
	query      market.Query
	quote      market.Quote
	generation uintptr
	err        error
}
type pricesPanel struct {
	offers                   market.Offers
	pendingFetch             market.Offers
	offerError               error
	offerStarted             time.Time
	request                  market.OfferRequest
	searchTime               time.Duration
	quoteStarted             time.Time
	cached                   bool
	hits                     []trade.Listing
	scroll, hoverRow         int
	filterError              string
	hover, loading           bool
	blockedHover, limitShown bool
	note, link               string
	quote                    market.Quote
	origin, hoverOrigin      point
	moved                    bool
}

func (a *application) priceQuery() market.Query {
	league := a.leagues.Name()
	s := &a.ui.search
	if a.demo || !a.leagues.IsPublic(league) || s.Item.Rarity == "Unique" && s.UniqueName() == "" {
		return market.Query{}
	}
	return market.Lookup(league, s.Item)
}

func (a *application) startMarket() func() {
	a.marketClient = market.New()
	a.exchange.init(a.configDir)
	if a.cfg.ListingsURL != "" {
		a.offerClient = market.New()
		a.offerClient.DisableFetchCache(a.leagues.DisabledCaches.Fetch)
	}
	a.applyPrivateLeagues()
	a.loadSession()
	a.marketClient.DisableNinjaCache(a.leagues.DisabledCaches.Ninja)
	a.applyLimitSettings()
	if a.configDir != "" && !a.demo {
		if a.offerClient != nil {
			a.offerClient.EnableLimitHistory(a.configDir, a.cfg.ListingsURL)
		}
		a.exchange.client.EnableLimitHistory(a.configDir, "currency-exchange/poe1")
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
	if r.query == (market.Query{}) {
		a.refreshing = false
		defer a.refreshLeagueList()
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
		p.note = a.language().Text("poe.ninja unavailable · hover again to retry", "poe.ninja недоступен · наведи курсор снова")
	default:
		a.cacheQuote(r.query, r.quote)
	}
	a.redraw()
}

// Cache empty results too. A missing market price is not a request failure.
func (a *application) cacheQuote(q market.Query, quote market.Quote) {
	a.prices.quote = quote
	a.prices.note = ""
	if a.leagues.DisabledCaches.Ninja {
		return
	}
	if a.quotes == nil || len(a.quotes) >= 100 {
		a.quotes = make(map[market.Query]market.Quote)
	}
	a.quotes[q] = quote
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
	inside := u.menu == noMenu && !onLimits && x >= 0 && x < u.px(width) && y >= u.px(u.tradeTop()+barHeight) && y < int(u.box.Bottom-u.box.Top) && u.drag.row == nil
	row := 0 // 1-based visible row, zero outside the listings.
	if inside {
		row = a.listingSlot(u.logical(y))
	}
	if a.prices.hoverRow != row {
		a.prices.hoverRow = row
		a.redraw()
	}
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
	link, err := a.ui.search.URL(a.leagues.Name())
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
	}
}

func (a *application) startPrice() {
	killTimer.Call(a.hwnd, timerHover)
	if a.ui.menu == noMenu && a.prices.hover {
		a.beginPrice()
	}
}

func (a *application) beginPrice() {
	p := &a.prices
	if !a.ui.visible || a.ui.search.Item.Base == "" || a.ui.drag.row != nil || a.ui.exchange != "" || a.ui.stash != nil {
		return
	}
	defer a.redraw()
	if a.ui.edit != 0 {
		a.finishEdit(true)
	}
	a.showCachedOffers()
	a.loadListings(false)
	if p.filterError != "" {
		return
	}
	q := a.priceQuery()
	if q == (market.Query{}) || p.loading || time.Since(p.quote.Fetched) < quoteTTL {
		return
	}
	if quote, ok := a.quotes[q]; ok && time.Since(quote.Fetched) < quoteTTL {
		p.quote = quote
		p.note = ""
	} else {
		p.loading = true
		p.quoteStarted = time.Now()
		p.note = ""
		p.quote = market.Quote{}
		ctx, cancel := context.WithCancel(a.marketContext)
		a.cancelPrice = cancel
		a.request(ctx, q)
	}
}
