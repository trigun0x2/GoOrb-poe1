package desktop

import "slices"

func (a *application) scroll(delta int) {
	u := &a.ui
	if u.visible && u.compareHover && u.compared != nil {
		if delta > 0 {
			u.compareOffset = max(0, u.compareOffset-1)
		} else {
			u.compareOffset++
		}
		a.redraw()
		return
	}
	if u.visible && u.stepBound(delta) {
		a.redraw()
		return
	}
	if u.visible && u.limitHover {
		if delta > 0 {
			u.limitOffset = max(0, u.limitOffset-1)
		} else {
			u.limitOffset++
		}
		a.redraw()
		return
	}
	if !u.visible || u.drag.row != nil || u.exchange != "" {
		return
	}
	if u.stash != nil {
		u.stash.scroll(delta)
		a.redraw()
		return
	}
	if a.parent != nil || a.prices.hover {
		step := 1
		if delta > 0 {
			step = -1
		}
		a.prices.scroll = max(0, min(a.prices.scroll+step, len(a.prices.hits)-a.listingRows()))
		if step > 0 && a.prices.scroll+a.listingRows() >= len(a.prices.hits) && a.prices.offers.More() {
			a.requestOffers(loadNextPage)
		}
		a.redraw()
		return
	}
	if u.collapsed || delta > 0 && u.offset == 0 || delta <= 0 && !u.more {
		return
	}
	u.finishEdit(true)
	if delta > 0 {
		u.offset--
	} else {
		u.offset++
	}
	u.arrangeFilters()
	a.redraw()
}
func (a *application) click(x, y int) {
	u := &a.ui
	if !u.visible || u.drag.row != nil {
		return
	}
	x, y = x*96/u.dpi, y*96/u.dpi
	if u.limitBar > 0 && y >= u.height()-u.limitBar {
		return
	}
	refreshLeft, pinLeft, closeLeft := u.titleButtons()
	a.finishEdit(true)
	defer a.redraw()
	if y < titleHeight && x >= closeLeft {
		if a.parent != nil {
			a.closePin()
		} else if a.demo {
			postQuit.Call(0)
		} else {
			a.hide()
		}
		return
	}
	if u.binding != nil {
		a.clickBinding(x, y)
		return
	}
	if u.sellerEditor != nil {
		a.clickSellers(x, y)
		return
	}
	if u.stash != nil {
		if y < titleHeight && x >= pinLeft && u.stash.fields[0] == 0 {
			if a.parent == nil {
				a.pin()
			} else {
				a.unpin()
			}
			return
		}
		a.clickStash(x, y)
		return
	}
	if u.search.Item.Base == "" {
		return
	}
	if y < titleHeight {
		switch {
		case x >= pinLeft:
			if a.parent != nil {
				a.unpin()
			} else {
				a.pin()
			}
		case x >= refreshLeft:
			a.refreshPrices()
		}
		return
	}
	if a.parent != nil {
		return
	}
	if u.exchange != "" {
		a.clickExchange(x, y)
		return
	}
	top := u.tradeTop()
	u.status = idleStatus
	if y >= scopeTop && y < scopeTop+modeHeight {
		a.clickScope(x)
		return
	}
	if y >= rarityTop && y < rarityTop+modeHeight && u.search.CanFilterRarity() {
		for _, option := range rarityOptions {
			if x >= option.left && x < option.right && option.value != u.search.Rarity {
				u.search.Rarity = option.value
				a.resetQuery()
				break
			}
		}
		return
	}
	statusHit := x >= margin && x < margin+statusWidth && y >= top+7 && y < top+barHeight-7
	modeHit := y >= modeTop && y < modeTop+modeHeight && x >= modeLeft-modeWidth && x < modeLeft+modeWidth*2
	if modeHit || statusHit {
		a.clearOffers()
	}
	switch {
	case u.compared != nil && x < modeLeft-modeWidth && y >= modeTop && y < modeTop+modeHeight:
		a.setComparison(nil)
	case modeHit:
		if x < modeLeft {
			for i := range u.search.Rows {
				u.search.Rows[i].Enabled = false
			}
			u.offset = 0
			u.arrangeFilters()
		} else {
			u.search.SetExact(x >= modeLeft+modeWidth)
		}
	case y >= top+barHeight+27 && a.prices.filterError == "":
		i := (y - top - barHeight - 27) / listingHeight
		idx := i + a.prices.scroll
		if i < a.listingRows() && idx < len(a.prices.hits) {
			lot := &a.prices.hits[idx]
			if u.compared == lot {
				a.setComparison(nil)
			} else {
				a.setComparison(lot)
			}
		}
	case y >= header && y < u.controlsTop():
		a.clickFilter(x, y, false)
	case y >= u.controlsTop() && y < top && x >= margin && x < width-margin:
		switch {
		case x < collapseEnd:
			u.collapsed = !u.collapsed
		case u.collapsed:
			return
		case x >= modsLeft:
			u.showMods = !u.showMods
		case u.extra:
			u.showHidden = !u.showHidden
		default:
			return
		}
		u.offset = 0
		u.arrangeFilters()
		a.prices.scroll = 0
	case u.tradeHit(x, y):
		a.openTrade()
	case statusHit:
		i := slices.Index(listingModes[:], u.search.Mode)
		u.search.Mode = listingModes[(i+1)%len(listingModes)]
	case u.scrollable() && y >= top+7 && y < top+barHeight-7 && x >= scrollLeft && x < scrollLeft+2*scrollWidth:
		if x < scrollLeft+scrollWidth {
			a.scroll(1)
		} else {
			a.scroll(-1)
		}
	}
}

const listingHeight = 40
