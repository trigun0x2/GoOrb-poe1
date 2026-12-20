package main

import (
	"context"
	"errors"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

// An explicit tray import overrides the configured source until cleared.
func (a *application) remoteOffers() bool {
	return !a.demo && a.offerClient != nil && len(a.snapshot) == 0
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
	p.waitingSearch = false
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
	p.hits, p.unfiltered = rows, 0
	if a.parent != nil && a.ui.visible && a.ui.exchange == "" {
		a.fitListings(len(rows))
	}
	if len(rows) == 0 {
		return
	}
	s := a.ui.search
	s.Rows = nil
	link, err := s.URL(a.leagueName())
	if err != nil || link == p.link {
		return
	}
	var all []trade.Listing
	if len(a.snapshot) != 0 {
		all = s.Match(a.snapshot)
	} else if cached, ok := a.root().offerCache[link]; ok && time.Since(cached.Fetched) < market.OfferTTL {
		all = cached.Rows
	}
	unit := currencyFor(rows[0].Currency)
	for _, lot := range all {
		if currencyFor(lot.Currency) == unit && (p.unfiltered == 0 || lot.Amount < p.unfiltered) {
			p.unfiltered = lot.Amount
		}
	}
}

func (a *application) needsOffers() bool {
	o := a.prices.offers
	return a.remoteOffers() && a.cancelOffers == nil && (time.Since(o.Fetched) >= market.OfferTTL || o.Pending())
}

func (a *application) showCachedOffers() {
	p := &a.prices
	if !a.remoteOffers() || p.link != "" || a.ui.edit != 0 {
		return
	}
	link, err := a.ui.search.URL(a.leagueName())
	if err != nil {
		return
	}
	if o, ok := a.root().offerCache[link]; ok && time.Since(o.Fetched) < 5*market.OfferTTL {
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

// Resume only a hover that was actually held back and is still active.
// Never replay a failed request or an unattended pinned search.
func (a *application) tickOfferLimit() {
	if !a.ui.visible {
		return
	}
	p := &a.prices
	active := !a.offerLimit().Until.IsZero()
	if !active && p.waitingSearch {
		p.waitingSearch = false
		if p.hover && a.parent == nil && a.needsOffers() {
			setTimer.Call(a.hwnd, timerHover, hoverDelay, 0)
		}
	}
	if a.parent != nil && (active || p.limitShown) {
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
	o := p.offers
	// Complete an interrupted fetch without spending a second search.
	if time.Since(o.Fetched) < market.OfferTTL {
		if o.Pending() {
			action = loadNextPage
		}
	} else if action == loadNextPage {
		action = searchOnHover
	}
	gate := a.offerLimit()
	if !gate.Until.IsZero() && (!gate.Last || action == searchOnHover) {
		p.waitingSearch = action == searchOnHover && p.hover && a.parent == nil
		if p.offers.Fetched.IsZero() {
			p.link = ""
		}
		return
	}
	p.waitingSearch = false
	// A search can move between an editable window and a pin mid-request.
	root := a.root()
	root.nextOfferSeq++
	a.offerSeq = root.nextOfferSeq
	seq, league, base := a.offerSeq, a.leagueName(), a.cfg.ListingsURL
	client, inbox, h := a.offerClient, root.inbox, root.hwnd
	p.offerError = nil
	p.offerStarted = time.Now()
	p.fetchCount = 0
	if action == loadNextPage {
		p.fetchCount = o.PageSize()
	}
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
		if action == loadNextPage {
			r.offers, r.err = client.NextOffers(ctx, base, league, o)
		} else {
			search := client.SearchOffers
			if action == searchOnClick && gate.Last {
				search = client.SearchOffersNow
			}
			r.offers, r.err = search(ctx, base, league, payload, func(n int) {
				send(marketResult{offerSeq: seq, fetchCount: n})
			})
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
	if r.fetchCount > 0 {
		p.fetchCount = r.fetchCount
		return
	}
	a.stopOffers()
	p.offerError = r.err
	if r.err != nil {
		if errors.Is(r.err, market.ErrLastSearch) {
			p.offerError = nil
			p.waitingSearch = p.hover && a.parent == nil
			if p.offers.Fetched.IsZero() {
				p.link = ""
			}
		}
		if r.offers.Pending() && len(p.hits) == 0 {
			p.offers = r.offers
		}
		return
	}
	p.cached = false
	if p.offers.Fetched != r.offers.Fetched {
		p.scroll = 0
	}
	p.offers = r.offers
	a.setHits(r.offers.Rows)
	a.root().cacheOffers(p.link, r.offers)
}

func (a *application) cacheOffers(link string, offers market.Offers) {
	if a.offerCache == nil {
		a.offerCache = make(map[string]market.Offers)
	}
	if old, ok := a.offerCache[link]; ok && old.Fetched.After(offers.Fetched) {
		return
	}
	if len(a.offerCache) >= 32 {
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
