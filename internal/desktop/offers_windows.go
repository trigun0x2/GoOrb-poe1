package desktop

import (
	"context"
	"errors"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func (a *application) remoteOffers() bool {
	return !a.demo && a.offerClient != nil
}

func (a *application) stopOffers() {
	if a.cancelOffers != nil {
		a.cancelOffers()
		a.cancelOffers = nil
		killTimer.Call(a.hwnd, timerOffers)
	}
}

func (a *application) clearOffers() {
	a.stopOffers()
	a.offerSeq = 0
	p := &a.prices
	p.offers = market.Offers{}
	p.pendingFetch = market.Offers{}
	p.blockedHover = false
	p.link, p.filterError, p.offerError = "", "", nil
	p.cached = false
	a.setHits(nil)
	p.scroll = 0
}

// Compare only with an existing result for this exact item and purchase mode.
// Changing a filter must never start another search in the background.
func (a *application) setHits(rows []trade.Listing) {
	a.setComparison(nil)
	p := &a.prices
	rows = a.sortedListings(a.ui.search.Refine(rows))
	p.scroll = min(p.scroll, max(0, len(rows)-1))
	p.hits, p.unfiltered = rows, 0
	p.summary = priceStats(rows)
	if a.parent != nil && a.ui.visible && a.ui.exchange == "" {
		a.fitListings(len(rows))
	}
	if len(rows) == 0 {
		return
	}
	s := a.ui.search
	s.Rows = nil
	link, err := s.URL(a.leagues.Name())
	if err != nil || link == p.link {
		return
	}
	cached, ok := a.root().offerCache[link]
	if !ok || !cached.Fresh() {
		return
	}
	unit := currencyFor(rows[0].Currency)
	for _, lot := range cached.Rows {
		if currencyFor(lot.Currency) == unit && (p.unfiltered == 0 || lot.Amount < p.unfiltered) {
			p.unfiltered = lot.Amount
		}
	}
}

// Keep the previous rows and their timestamp visible while retrying a refresh.
func (p *pricesPanel) nextOffers() market.Offers {
	if p.pendingFetch.Fresh() {
		return p.pendingFetch
	}
	return p.offers
}

func (a *application) needsOffers() bool {
	o := a.prices.nextOffers()
	return a.remoteOffers() && a.cancelOffers == nil && (!o.Fresh() || o.Pending())
}

func (a *application) showCachedOffers() {
	p := &a.prices
	if !a.remoteOffers() || p.link != "" || a.ui.edit != 0 {
		return
	}
	link, err := a.ui.search.URL(a.leagues.Name())
	if err != nil {
		return
	}
	if o, ok := a.root().offerCache[link]; ok && o.Fresh() && !o.Pending() {
		p.link = link
		p.offers = o
		a.setHits(o.Rows)
		p.cached = true
	}
}

func (a *application) offerLimit() market.SearchLimit {
	if !a.remoteOffers() || a.ui.exchange != "" || a.ui.search.Item.Base == "" {
		return market.SearchLimit{}
	}
	return a.offerClient.SearchLimit()
}

// Countdown ticks repaint pins only. Expiry never schedules a request.
func (a *application) tickOfferLimit() {
	if a.parent != nil && a.ui.visible && (a.prices.limitShown || !a.offerLimit().Until.IsZero()) {
		a.redraw()
	}
}

type offerAction uint8

const (
	searchOnHover offerAction = iota
	searchOnClick
	loadNextPage
)

func (a *application) requestOffers(action offerAction) {
	p := &a.prices
	if !a.remoteOffers() || p.link == "" || a.cancelOffers != nil {
		return
	}
	payload, err := a.ui.search.Payload()
	if err != nil {
		p.filterError = err.Error()
		return
	}
	o := p.nextOffers()
	// Complete an interrupted fetch without spending a second search.
	if o.Fresh() {
		if o.Pending() {
			action = loadNextPage
		}
	} else if action == loadNextPage {
		action = searchOnHover
	}
	if action != loadNextPage && (!a.offerLimit().Until.IsZero() || action == searchOnHover && p.blockedHover) {
		p.blockedHover = p.hover && a.parent == nil
		if p.offers.Fetched.IsZero() {
			p.link = ""
		}
		return
	}
	p.blockedHover = false
	// A search can move between an editable window and a pin mid-request.
	root := a.root()
	// A cached list of IDs is optional. Only reuse it for a normal check,
	// after the hover guard. Explicit refresh must always get new IDs.
	if action == searchOnHover {
		if cached := root.offerCache[p.link]; cached.Pending() && cached.Fresh() {
			o, action = cached, loadNextPage
		}
	}
	root.nextOfferSeq++
	a.offerSeq = root.nextOfferSeq
	seq, league, base := a.offerSeq, a.leagues.Name(), a.cfg.ListingsURL
	client, inbox, h := a.offerClient, root.inbox, root.hwnd
	p.offerError = nil
	p.offerStarted = time.Now()
	p.request = market.OfferRequest{}
	p.searchTime = 0
	ctx, cancel := context.WithCancel(a.marketContext)
	a.cancelOffers = cancel
	setTimer.Call(a.hwnd, timerOffers, 250, 0)
	go func() {
		send := func(r marketResult) {
			if ctx.Err() != nil {
				return
			}
			select {
			case inbox <- r:
				postMessage.Call(h, wmMarket, 0, 0)
			case <-ctx.Done():
			}
		}
		r := marketResult{offerSeq: seq}
		onRequest := func(req market.OfferRequest) {
			send(marketResult{offerSeq: seq, request: req})
		}
		if action == loadNextPage {
			r.offers, r.err = client.NextOffers(ctx, base, league, o, onRequest)
		} else {
			search := client.SearchOffers
			if action == searchOnClick {
				search = client.RefreshOffers
			}
			r.offers, r.err = search(ctx, base, league, payload, onRequest)
		}
		send(r)
	}()
}

func (a *application) receiveOffers(r marketResult) {
	if r.offerSeq != a.offerSeq || !a.ui.visible || a.cancelOffers == nil {
		return
	}
	defer a.redraw()
	p := &a.prices
	if !r.request.Started.IsZero() {
		if r.request.Endpoint == market.RateFetch && !p.request.Started.IsZero() {
			p.searchTime = r.request.Started.Sub(p.request.Started)
		}
		p.request = r.request
		return
	}
	a.stopOffers()
	a.finishOffers(r)
}

func (a *application) finishOffers(r marketResult) {
	p := &a.prices
	p.offerError = r.err
	if r.err != nil {
		if errors.Is(r.err, market.ErrLimited) {
			p.blockedHover = p.hover && a.parent == nil
			if p.offers.Fetched.IsZero() {
				p.link = ""
			}
		}
		if r.offers.Pending() {
			p.pendingFetch = r.offers
		}
		return
	}
	p.cached = false
	p.pendingFetch = market.Offers{}
	if p.offers.Fetched != r.offers.Fetched {
		p.scroll = 0
	}
	p.offers = r.offers
	a.setHits(r.offers.Rows)
	a.root().cacheOffers(p.link, r.offers)
}

func (a *application) cacheOffers(link string, offers market.Offers) {
	if a.leagues.DisabledCaches.Search {
		return
	}
	if a.leagues.DisabledCaches.Fetch {
		offers = offers.SearchOnly()
		if offers.Fetched.IsZero() {
			return
		}
	}
	if a.offerCache == nil {
		a.offerCache = make(map[string]market.Offers)
	}
	if old, ok := a.offerCache[link]; ok && !offers.Advances(old) {
		return
	}
	if _, exists := a.offerCache[link]; !exists && len(a.offerCache) >= 32 {
		var oldestKey string
		for k, o := range a.offerCache {
			if oldestKey == "" || o.Fetched.Before(a.offerCache[oldestKey].Fetched) {
				oldestKey = k
			}
		}
		delete(a.offerCache, oldestKey)
	}
	a.offerCache[link] = offers
}
