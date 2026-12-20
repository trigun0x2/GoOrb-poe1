package main

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"golang.org/x/sys/windows"
)

const (
	width       = 466
	header      = 216
	rowHeight   = 52
	footer      = 204
	margin      = 16
	fieldWidth  = 62
	fieldMax    = width - margin - fieldWidth - 4
	fieldMin    = fieldMax - fieldWidth - 8
	fieldY      = 4
	fieldHeight = 24
	modeTop     = header - 36
	modeLeft    = width - margin - 2*modeWidth
	modeHeight  = 26
	modeWidth   = 57
	titleHeight = 34
	closeLeft   = width - 38
	pinLeft     = closeLeft - 34
	refreshLeft = pinLeft - 34
	tradeWidth  = 72
	statusWidth = 82
	tradeLeft   = width - margin - tradeWidth
	barHeight   = 40
	scrollWidth = 36
	scrollLeft  = tradeLeft - 2*scrollWidth - 8
	idleStatus  = ""
)

type overlay struct {
	search                          trade.Search
	stash                           *stashPanel
	binding                         *bindingEditor
	exchange                        string
	status                          string
	visible, tracking               bool
	altHidden, restoreMarker        bool
	limitBar, limitOffset           int
	limitHover                      bool
	limitSide                       rect
	collapsed, showHidden, showMods bool
	lines                           []filterLine
	extra, more                     bool
	hovered                         int
	compared                        *trade.Listing
	column, hoverColumn             *trade.Row
	compareSide                     rect
	compareLines                    []trade.ListingLine
	compareOffset                   int
	compareHover                    bool
	dpi, offset                     int
	bufferWidth, bufferHeight       int
	userSized                       bool
	drag                            sliderDrag
	box                             rect
	edit                            uintptr
	wheelDelta                      int
	field                           *string
	fonts                           [actionFont + 1]uintptr
	currencyIcons                   map[iconKey]uintptr
	dc, bmp, old                    uintptr
}

func cursor() point {
	var p point
	cursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}
func screen(p point) (rect, int) {
	packed := uintptr(uint32(p.x)) | uintptr(uint32(p.y))<<32
	h, _, _ := monitorFromPoint.Call(packed, 2)
	m := monitor{size: uint32(unsafe.Sizeof(monitor{}))}
	monitorInfo.Call(h, uintptr(unsafe.Pointer(&m)))
	var dx, dy uint32
	monitorDPI.Call(h, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	if dx == 0 {
		dx = 96
	}
	return m.bounds, int(dx)
}
func (u *overlay) px(n int) int { return (n*u.dpi + 48) / 96 }
func (u *overlay) height() int  { return (int(u.box.Bottom-u.box.Top)*96 + u.dpi - 1) / u.dpi }
func (u *overlay) panelWidth() int {
	if u.bufferWidth == 0 {
		return width
	}
	return (u.bufferWidth*96 + u.dpi/2) / u.dpi
}

func (u *overlay) tradeHit(x, y int) bool {
	return x >= tradeLeft && x < tradeLeft+tradeWidth && y >= u.tradeTop()+7 && y < u.tradeTop()+barHeight-7
}

func (u *overlay) layout(p point, area rect, dpi int) {
	w, h := int(area.Right-area.Left), int(area.Bottom-area.Top)
	dpi = max(1, min(dpi, w*96/width, h*96/(header+footer+rowHeight+u.limitBar)))
	if u.exchange != "" {
		dpi = max(1, min(dpi, h*96/(exchangeHeight+u.limitBar)))
	}
	u.prepare(dpi, h)

	pw := int32(u.px(width))
	anchor := p
	if u.stash != nil {
		anchor.x = area.Left
	}
	x := panelX(area, anchor, pw)
	u.box = rect{Left: x, Top: area.Top, Right: x + pw, Bottom: area.Bottom}
	u.arrangeFilters()
	if u.search.Item.Base == "" || u.exchange != "" {
		height := 190
		if u.binding != nil {
			height = bindingHeight
		} else if u.stash != nil {
			height = stashHeight
		} else if u.exchange != "" {
			height = exchangeHeight + u.limitBar
		}
		ph := int32(u.px(height))
		top := p.y - int32(u.px(32))
		if u.stash != nil {
			// EE2's first stash search widget anchors its top at 46% of the game.
			top = area.Top + (int32(h)*46+50)/100
		}
		u.box.Top = max(area.Top, min(top, area.Bottom-ph))
		u.box.Bottom = u.box.Top + ph
	}
	if u.search.Item.Base == "" && u.stash == nil {
		u.placeAtCursor(p, area)
	}
}

func (u *overlay) placeAtCursor(p point, area rect) {
	pw := u.box.Right - u.box.Left
	u.box.Left = max(area.Left, min(p.x-int32(u.px(16)), area.Right-pw))
	u.box.Right = u.box.Left + pw
}

func (a *application) present(text string) {
	start := time.Now()
	it, err := item.Parse(text)
	if err != nil {
		a.showError(a.clientLanguage.Text(err.Error(), "В буфере нет предмета PoE 2 (RU / EN)"))
		return
	}
	search := trade.New(it)
	search.Mode = a.leagues.Mode.Normalize()
	a.display(search, idleStatus)
	if a.ui.visible && a.game != 0 && !a.demo {
		a.marker.show(a.hwnd, a.copyOrigin, a.ui.px(10))
		// Alt may have gone down while waiting for the game clipboard.
		if pressed(vkAlt) && foreground() == a.game {
			a.setAltHidden(true)
		}
	}
	slog.Debug("text to paint", "duration", time.Since(start))
	a.rememberLanguage(it.Language)
}
func (a *application) showError(message string) {
	a.display(trade.Search{}, message)
}
func (a *application) display(s trade.Search, status string) {
	a.marker.hide()
	u := &a.ui
	u.altHidden, u.restoreMarker = false, false
	if u.stash != nil || u.binding != nil {
		a.hide()
	}
	u.tracking = false
	a.resetPrices()
	u.cancelDrag()
	u.finishEdit(false)
	a.generation++
	u.search = s
	a.restoreColumn()
	u.exchange = market.ExchangeItem(s.Item)
	if u.exchange != "" {
		a.startExchange(false)
	}
	u.status = status
	u.offset = 0
	u.collapsed, u.showHidden, u.showMods = false, false, false
	p := cursor()
	if a.game != 0 && s.Item.Base != "" {
		p = a.copyOrigin
	}
	a.showPanel(p)
}

func (a *application) showPanel(p point) {
	u := &a.ui
	// Shift+Space also works with the pointer outside a windowed game.
	if u.stash != nil && a.game != 0 {
		var b rect
		if ok, _, _ := getWindowRect.Call(a.game, uintptr(unsafe.Pointer(&b))); ok != 0 {
			p = point{(b.Left + b.Right) / 2, (b.Top + b.Bottom) / 2}
		}
	}
	u.limitBar, u.limitOffset, u.limitHover = 0, 0, false
	u.compareHover = false
	hadSide := u.sideBox() != (rect{})
	u.limitSide, u.compareSide = rect{}, rect{}
	attached := a.leagues.ShowRateLimit && u.search.Item.Base != ""
	if !attached && u.search.Item.Base != "" {
		u.limitBar = limitBarHeight
	}
	a.prices.origin = p
	a.prices.hoverOrigin = p
	bounds, dpi := screen(p)
	bounds = gameArea(a.game, bounds, p)
	if attached || u.compared != nil {
		dpi = min(dpi, (int(bounds.Right-bounds.Left)-1)*96/(width+limitSideWidth))
	}
	u.layout(p, bounds, dpi)
	a.avoidPins(bounds)
	if attached || u.compared != nil {
		// A DPI change can have released the drawing context used to wrap the card.
		if u.compared != nil && u.dc == 0 {
			if dc, _, _ := getDC.Call(a.hwnd); dc != 0 {
				u.buffer(dc)
				releaseDC.Call(a.hwnd, dc)
			}
		}
		u.prepareComparison()
		u.attachSide(bounds, p, a.sideLimitLines())
	}
	b := u.windowBox()
	if (attached || hadSide || u.compared != nil) && !a.applySideRegion() {
		slog.Warn("could not set panel region")
		setWindowRgn.Call(a.hwnd, 0, 0)
		u.limitSide, u.compareSide = rect{}, rect{}
		if u.search.Item.Base != "" {
			u.limitBar = limitBarHeight
		}
		u.layout(p, bounds, dpi)
		b = u.box
	}
	if !a.demo && a.outsideHook == 0 {
		if err := a.watchOutsideClicks(); err != nil {
			slog.Warn("outside clicks unavailable", "error", err)
		}
	}
	u.visible = true
	flags := uintptr(0x10) // SWP_NOACTIVATE
	if !u.altHidden {
		flags |= 0x40 // SWP_SHOWWINDOW
	}
	if ok, _, e := setWindowPos.Call(a.hwnd, ^uintptr(0), uintptr(b.Left), uintptr(b.Top), uintptr(b.Right-b.Left), uintptr(b.Bottom-b.Top), flags); ok == 0 {
		slog.Error("show overlay", "error", e)
		a.hide()
		return
	}
	a.redraw()
	updateWindow.Call(a.hwnd)
}

// Keep the check logically open so in-flight results still reach this item.
// The comparison and rate-limit cards are part of the same native window.
func (a *application) setAltHidden(hidden bool) {
	u := &a.ui
	if !u.visible || u.altHidden == hidden || u.search.Item.Base == "" || a.parent != nil {
		return
	}
	u.altHidden = hidden
	if hidden {
		a.endDrag()
		killTimer.Call(a.hwnd, timerHover)
		a.prices.hover = false
		if a.marker.hwnd != 0 {
			visible, _, _ := showWindow.Call(a.marker.hwnd, 0)
			u.restoreMarker = visible != 0
		}
		showWindow.Call(a.hwnd, 0) // SW_HIDE
		return
	}
	// Showing the window can generate WM_MOUSEMOVE under a stationary cursor.
	a.prices.hoverOrigin, a.prices.moved = cursor(), false
	showWindow.Call(a.hwnd, 8) // SW_SHOWNA keeps keyboard focus in the game.
	if u.restoreMarker {
		showWindow.Call(a.marker.hwnd, 8)
		u.restoreMarker = false
	}
	a.redraw()
}

func (a *application) hide() {
	u := &a.ui
	if !u.visible {
		return
	}
	u.visible = false
	u.altHidden, u.restoreMarker = false, false
	a.marker.hide()
	if u.sideBox() != (rect{}) {
		setWindowRgn.Call(a.hwnd, 0, 0)
		u.limitSide, u.compareSide = rect{}, rect{}
	}
	if u.binding != nil {
		if u.binding.field != 0 {
			destroyWindow.Call(u.binding.field)
		}
		u.binding = nil
	}
	if u.stash != nil {
		u.stash.closeEditors()
		u.stash = nil
	}
	a.stopWatchingClicks()
	a.resetPrices()
	u.cancelDrag()
	u.finishEdit(false)
	u.tracking = false
	u.compared = nil
	u.column, u.hoverColumn = nil, nil
	u.search = trade.Search{}
	u.lines = u.lines[:0]
	u.exchange = ""
	a.generation++
	// A zero-sized popup avoids the slower hide/show path between checks.
	// A focused editor must relinquish activation instead.
	if foreground() != a.hwnd {
		if ok, _, _ := setWindowPos.Call(a.hwnd, 0, 0, 0, 0, 0, 0x16); ok != 0 {
			return
		}
	}
	showWindow.Call(a.hwnd, 0)
}
func (a *application) redraw() {
	if a.ui.visible {
		invalidate.Call(a.hwnd, 0, 0)
	}
}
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

func (a *application) listingRows() int {
	if a.parent != nil {
		return max(1, (a.ui.height()-pinChrome)/listingHeight)
	}
	u := &a.ui
	return max(1, (u.height()-u.limitBar-u.tradeTop()-barHeight-52)/listingHeight)
}
func (a *application) drawPrices(y int, status listingStatus) {
	u, p := &a.ui, &a.prices
	w := u.panelWidth()
	listed, ageWidth := w-100, 90
	showMode := a.parent != nil && w >= 430 && u.column == nil
	if showMode || u.column != nil {
		listed, ageWidth = w-172, 86
		if w < 430 {
			listed, ageWidth = w-140, 60
		}
	}
	seller, sellerEnd := 152, listed
	columnDPS := u.column != nil && u.column.ColumnKey() == "pdps"
	withDPS := u.search.Item.DPS > 0 && !columnDPS
	if withDPS {
		seller, sellerEnd = 124, listed-71
		if w < width {
			seller = 102
		}
	}
	lang := u.search.Item.Language
	bg := uintptr(panel)
	if p.hover {
		bg = selected
	}
	u.fill(1, y, w-2, 26, bg)
	if !a.drawSearchWarning(y, w) {
		u.text(margin, y, seller-margin, 25, 2, dim, lang.Text("Price", "Цена"), false)
		u.text(seller, y, sellerEnd-seller, 25, 2, dim, lang.Text("Seller", "Продавец"), false)
		if withDPS {
			u.text(sellerEnd, y, listed-sellerEnd-4, 25, 6, dim, lang.Text("Phys. DPS", "Физ. DPS"), true)
		}
		u.text(listed, y, ageWidth, 25, 2, dim, lang.Text("Listed", "Давность"), false)
		if u.column != nil {
			title := lang.Text("Roll", "Ролл")
			if columnDPS {
				title = lang.Text("Phys. DPS", "Физ. DPS")
			}
			u.text(w-78, y, 70, 25, 6, columnYellow, title, true)
		} else if showMode {
			u.text(w-84, y, 74, 25, 6, mint, u.modeLabel(), true)
		}
		u.fill(margin, y+25, w-2*margin, 1, lineColor)
	}
	if len(p.hits) == 0 || u.status != "" || p.filterError != "" {
		top := y + 34
		u.rounded(margin, top, w-2*margin, 64, bg)
		u.text(margin+6, top+4, w-2*margin-12, 28, 3, status.color, status.title, true)
		u.text(margin+6, top+30, w-2*margin-12, 24, 2, dim, status.hint, true)
		return
	}
	for i, lot := range p.hits[p.scroll:] {
		if i >= a.listingRows() {
			break
		}
		top := y + 27 + i*listingHeight
		if u.compared == &p.hits[p.scroll+i] {
			u.fill(1, top, w-2, listingHeight, selected)
			u.fill(1, top+3, 3, listingHeight-6, mint)
		}
		u.fill(1, top+listingHeight-1, w-2, 1, lineColor)
		if u.column != nil {
			label, fg := "—", uintptr(dim)
			if v, ok := lot.Roll(*u.column); ok {
				label, fg = u.column.RollText(v), columnYellow
			}
			u.text(w-78, top, 70, listingHeight, 3, fg, label, true)
		}
		u.drawPrice(margin, top, seller-margin-5, listingHeight, fmt.Sprintf("%g", lot.Amount), lot.Currency, white)
		age := "—"
		if !lot.Indexed.IsZero() {
			d := max(0, time.Since(lot.Indexed))
			switch {
			case d < time.Minute:
				age = lang.Text("<1m", "<1 мин")
			case d < time.Hour:
				age = fmt.Sprintf(lang.Text("%dm", "%d мин"), int(d.Minutes()))
			case d < 24*time.Hour:
				age = fmt.Sprintf(lang.Text("%dh", "%d ч"), int(d.Hours()))
			default:
				age = lot.Indexed.Local().Format(lang.Text("02 Jan 06", "02.01.06"))
			}
		}
		u.text(listed, top, ageWidth, listingHeight, 2, dim, age, false)
		u.text(seller, top, sellerEnd-seller-8, listingHeight, 5, white, lot.Seller, false)
		if withDPS {
			value := "—"
			if v, ok := lot.PhysicalDPS(); ok {
				value = fmt.Sprintf("%.1f", v)
			}
			u.text(sellerEnd, top, listed-sellerEnd-4, listingHeight, 3, mint, value, true)
		}
	}
	end := min(p.scroll+a.listingRows(), len(p.hits))
	source := lang.Text("Imported listings", "Из сохранённых лотов")
	tint := uintptr(dim)
	if a.remoteOffers() {
		source = lang.Text("Fetched at ", "Получено в ") + p.offers.Fetched.Local().Format("15:04:05")
		switch {
		case p.offerError != nil:
			source = status.hint
			tint = status.color
		case a.cancelOffers != nil:
			source = status.title
			tint = status.color
		case p.offers.More():
			source += lang.Text(" · More ↓", " · Ещё лоты ↓")
		}
	}
	u.text(margin, y+28+(end-p.scroll)*listingHeight, w-margin*2, 22, 2, tint, fmt.Sprintf(lang.Text("%d–%d of %d  ·  %s", "%d–%d из %d  ·  %s"), p.scroll+1, end, len(p.hits), source), false)
}

// The first offer determines the unit. Never order raw numbers across currencies.
func priceStats(rows []trade.Listing) (unit string, low, median float64, count int) {
	if len(rows) == 0 {
		return
	}
	unit = rows[0].Currency
	symbol := currencyFor(unit)
	amounts := make([]float64, 0, len(rows))
	for _, lot := range rows {
		if currencyFor(lot.Currency) == symbol {
			amounts = append(amounts, lot.Amount)
		}
	}
	slices.Sort(amounts)
	n := len(amounts)
	return unit, amounts[0], amounts[(n-1)/2]/2 + amounts[n/2]/2, n
}

func (a *application) drawEstimate() {
	u, p := &a.ui, &a.prices
	lang := u.search.Item.Language
	if a.priceQuery() == (market.Query{}) {
		return
	}
	if p.quote.Price == 0 {
		note := p.note
		if !p.quote.Fetched.IsZero() {
			note = lang.Text("No price estimate", "Нет оценки цены")
		}
		if note == "" {
			note = lang.Text("Hover listings for PoE2Scout estimate", "Оценка PoE2Scout при наведении на лоты")
		}
		u.text(margin, 84, width-2*margin, 18, 6, dim, note, true)
		return
	}
	u.drawPrice(margin, 84, 108, 18, fmt.Sprintf("%.5g", p.quote.Price), "exalted", 0xffdf80)
	u.text(margin+108, 84, 80, 18, 2, dim, "PoE2Scout", false)
	if len(p.quote.History) > 0 {
		prev := p.quote.History[0]
		change := (p.quote.Price/prev.Price - 1) * 100
		color := uintptr(0x9fd6be)
		if change < 0 {
			color = red
		}
		u.text(margin+190, 84, 125, 18, 2, color, fmt.Sprintf("%+.1f%% · %s", change, prev.Time.Format("02.01")), false)
	}
}

func (a *application) startEdit(field *string, x, y int, fallback string) {
	u := &a.ui
	value := *field
	if value == "" {
		value = fallback
	}
	setForeground.Call(a.hwnd)
	w, height := fieldWidth, fieldHeight
	if u.exchange != "" {
		w, height = exchangeFieldWidth, 28
	}
	edit, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("EDIT"))), uintptr(unsafe.Pointer(wide(value))), 0x50800081, uintptr(u.mainInset()+u.px(x)), uintptr(u.px(y)), uintptr(u.px(w)), uintptr(u.px(height)), a.hwnd, 0, 0, 0)
	if edit == 0 {
		slog.Error("create edit", "error", err)
		return
	}
	u.edit, u.field = edit, field
	u.wheelDelta = 0
	sendMessage.Call(edit, 0x30, u.fonts[3], 1)
	sendMessage.Call(edit, 0xc5, 12, 0)
	setFocus.Call(edit)
	sendMessage.Call(edit, 0xb1, 0, ^uintptr(0))
}
func (a *application) textField(value string, y int, limit uintptr) uintptr {
	u := &a.ui
	h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(wide("EDIT"))), uintptr(unsafe.Pointer(wide(value))),
		0x50000080, uintptr(u.px(margin+9)), uintptr(u.px(y)), uintptr(u.px(width-2*margin-18)), uintptr(u.px(23)), a.hwnd, 0, 0, 0)
	if h != 0 {
		sendMessage.Call(h, 0x30, u.fonts[0], 1)
		sendMessage.Call(h, 0xc5, limit, 0)
	}
	return h
}

func editorText(h uintptr) string {
	var b [4097]uint16
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return windows.UTF16ToString(b[:])
}

func (u *overlay) boundText() string {
	return strings.ReplaceAll(strings.TrimSpace(editorText(u.edit)), ",", ".")
}

func (u *overlay) finishEdit(commit bool) {
	if u.edit == 0 {
		return
	}
	edit := u.edit
	if commit {
		if u.exchange == "" {
			*u.field = u.boundText()
		} else {
			*u.field = editorText(edit)
		}
	}
	u.edit = 0
	u.field = nil
	destroyWindow.Call(edit)
}

func (u *overlay) release() {
	for _, icon := range u.currencyIcons {
		if icon != 0 {
			destroyIcon.Call(icon)
		}
	}
	u.currencyIcons = nil
	u.releaseBuffer()
	for i, f := range u.fonts {
		if f != 0 {
			deleteObject.Call(f)
			u.fonts[i] = 0
		}
	}
}
func (u *overlay) releaseBuffer() {
	if u.dc != 0 {
		selectObject.Call(u.dc, u.old)
		deleteObject.Call(u.bmp)
		deleteDC.Call(u.dc)
		u.dc = 0
	}
}
func (u *overlay) resizeBuffer(w, h int) {
	if u.bufferWidth != w || u.bufferHeight != h {
		u.releaseBuffer()
		u.bufferWidth, u.bufferHeight = w, h
	}
}
func (u *overlay) prepare(dpi, height int) {
	if u.dpi == dpi && u.bufferHeight == height {
		return
	}
	u.release()
	u.dpi = dpi
	u.bufferWidth = u.px(width)
	u.bufferHeight = height
	u.createFonts()
}

// Realize fonts and allocate the bitmap without showing a window or reading pixels.
func (a *application) warmUp() {
	bounds, dpi := screen(cursor())
	u := &a.ui
	u.prepare(dpi, int(bounds.Bottom-bounds.Top))
	dc, _, _ := getDC.Call(a.hwnd)
	if dc == 0 {
		return
	}
	defer releaseDC.Call(a.hwnd, dc)
	if u.buffer(dc) {
		for i := range u.fonts {
			u.text(0, 0, width, 32, i, white, "GoOrb  0123456789  ±%  ✓ ↑ ↓ ↗ × ›", false)
		}
	}
}

func (u *overlay) buffer(dc uintptr) bool {
	if u.dc == 0 {
		u.dc, _, _ = createDC.Call(dc)
		u.bmp, _, _ = bitmap.Call(dc, uintptr(u.bufferWidth), uintptr(u.bufferHeight))
		if u.dc == 0 || u.bmp == 0 {
			if u.bmp != 0 {
				deleteObject.Call(u.bmp)
			}
			if u.dc != 0 {
				deleteDC.Call(u.dc)
			}
			u.dc = 0
			slog.Error("GDI back buffer unavailable")
			return false
		}
		u.old, _, _ = selectObject.Call(u.dc, u.bmp)
		bgMode.Call(u.dc, 1)
	}
	return true
}

func (a *application) paint(h uintptr) {
	var ps paintStruct
	dc, _, _ := beginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer endPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	u := &a.ui
	if !u.visible || dc == 0 || !u.buffer(dc) {
		return
	}
	if d := u.drag; d.row != nil && ps.area.Top >= int32(u.px(d.top)) && ps.area.Bottom <= int32(u.px(d.top+rowHeight)) {
		u.fill(0, d.top, width, rowHeight, lineColor)
		u.fill(1, d.top, width-2, rowHeight, dark)
		u.drawRow(u.lineAt(d.top))
	} else {
		a.draw()
	}
	bitBlt.Call(dc, uintptr(u.mainInset()), 0, uintptr(u.bufferWidth), uintptr(u.box.Bottom-u.box.Top), u.dc, 0, 0, 0x00cc0020)
	// Reuse the price panel's bitmap after copying it to the window.
	if r := u.compareSide; r != (rect{}) && ps.area.Right > r.Left && ps.area.Left < r.Right {
		u.drawComparison()
		bitBlt.Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), u.dc, 0, 0, 0x00cc0020)
	}
	if r := u.limitSide; r != (rect{}) && ps.area.Right > r.Left && ps.area.Left < r.Right && ps.area.Bottom > r.Top {
		a.drawLimitBar(time.Now(), a.snapshots())
		bitBlt.Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), u.dc, 0, 0, 0x00cc0020)
	}
}

const (
	white     = 0xf1f3f5
	dim       = 0xabb6c3
	red       = 0xff6368
	dark      = 0x14191f
	panel     = 0x1c222b
	lineColor = 0x333e49
	mint      = 0x77e3c2
	gold      = 0xf4c783
	selected  = 0x1a2a29
)

func color(rgb uintptr) uintptr { return rgb>>16 | rgb&0xff00 | (rgb&255)<<16 }
func (u *overlay) area(x, y, w, h int) rect {
	return rect{Left: int32(u.px(x)), Top: int32(u.px(y)), Right: int32(u.px(x + w)), Bottom: int32(u.px(y + h))}
}
func (u *overlay) fill(x, y, w, h int, rgb uintptr) {
	r := u.area(x, y, w, h)
	brush, _, _ := stockObject.Call(18)
	brushColor.Call(u.dc, color(rgb))
	fillRect.Call(u.dc, uintptr(unsafe.Pointer(&r)), brush)
}
func (u *overlay) text(x, y, w, h, style int, rgb uintptr, s string, center bool) {
	r := u.area(x, y, w, h)
	selectObject.Call(u.dc, u.fonts[style])
	textColor.Call(u.dc, color(rgb))
	flags := uintptr(0x8824) // single line, vertical centre, ellipsis, literal ampersands
	if center {
		flags++
	}
	drawText.Call(u.dc, uintptr(unsafe.Pointer(wide(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}
func (a *application) draw() {
	u := &a.ui
	w, h := u.panelWidth(), u.height()
	it := u.search.Item
	u.fill(0, 0, w+1, h, lineColor)
	u.fill(1, 1, w-2, h-2, dark)
	u.fill(1, 1, w-2, 33, panel)
	a.drawTitle()
	if u.binding != nil {
		a.drawBinding()
		return
	}
	if u.stash != nil {
		a.drawStash()
		return
	}
	if it.Base == "" {
		u.text(margin, 44, width-2*margin, 34, 1, white, a.clientLanguage.Text("Copy unavailable", "Не удалось прочитать предмет"), false)
		u.text(margin, 80, width-2*margin, 42, 0, red, u.status, false)
		u.text(margin, h-46, width-2*margin, 26, 0, dim, a.clientLanguage.Text("Hover an item (EN / RU) and press ", "Наведи на предмет (RU / EN) и нажми ")+a.cfg.Hotkey, false)
		return
	}
	if a.parent != nil {
		if u.exchange != "" {
			a.drawExchangePin()
		} else {
			a.drawPrices(titleHeight, a.listingStatus())
		}
		for i := 0; i < 3; i++ {
			for j := 0; j <= i; j++ {
				u.fill(w-5-4*j, h-13+4*i, 2, 2, dim)
			}
		}
		return
	}
	if u.exchange != "" {
		a.drawExchange()
		a.drawLimits()
		return
	}
	a.drawFilters()
	unit, low, median, count := priceStats(a.prices.hits)
	tr := it.Language.Text
	u.text(318, 38, 132, 22, 2, dim, tr("Min. price", "Мин. цена"), true)
	if count > 0 {
		symbol := currencyFor(unit)
		if base := a.prices.unfiltered; base > 0 {
			u.text(330, 84, 130, 18, 6, dim, fmt.Sprintf(tr("All · %g %s", "Все · %g %s"), base, symbol.label), true)
		}
		label := fmt.Sprintf("%g %s", low, symbol.label)
		w := u.textWidth(1, label)
		if w <= 100 {
			x := 318 + (132-w-29)/2
			x += u.drawCurrencyIcon(symbol, x, 57, 30, 24)
			u.text(x, 57, 450-x, 30, 1, white, label, false)
		} else {
			u.drawPrice(318, 57, 132, 30, fmt.Sprintf("%g", low), unit, white)
		}
	} else {
		u.text(318, 57, 132, 30, 1, dim, "—", true)
	}
	top := u.tradeTop()
	u.fill(margin, top, width-2*margin, 1, lineColor)
	u.text(margin, top+7, 18, barHeight-14, symbolFont, dim, "⇄", true)
	u.text(margin+20, top+7, statusWidth-20, barHeight-14, 5, dim, u.modeLabel(), false)
	status := a.listingStatus()
	left := margin + statusWidth + 10
	if count > 0 && a.cancelOffers == nil && a.prices.offerError == nil && !u.scrollable() {
		u.text(left, top, 105, barHeight, 2, dim, fmt.Sprintf(tr("Median · %d", "Медиана · %d"), count), false)
		u.drawPrice(left+105, top, tradeLeft-left-108, barHeight, fmt.Sprintf("%.6g", median), unit, white)
	} else {
		u.fill(left, top+17, 6, 6, status.color)
		u.text(left+12, top, scrollLeft-left-12, barHeight, 5, status.color, status.badge, false)
	}
	if u.scrollable() {
		for i, label := range []string{"↑", "↓"} {
			x := scrollLeft + i*scrollWidth
			u.fill(x, top+7, scrollWidth-3, barHeight-14, panel)
			u.text(x, top+7, scrollWidth-3, barHeight-14, symbolFont, white, label, true)
		}
	}
	u.rounded(tradeLeft, top+10, tradeWidth, barHeight-20, lineColor)
	u.text(tradeLeft, top+10, tradeWidth-14, barHeight-20, 5, white, it.Language.Text("Trade", "Трейд"), true)
	u.text(tradeLeft+tradeWidth-20, top+10, 16, barHeight-20, symbolFont, white, "↗", true)
	a.drawPrices(top+barHeight, status)
	a.drawLimits()
	if u.hovered >= 0 {
		for _, l := range u.lines {
			if l.index == u.hovered && l.tooltip {
				u.drawFullLabel(l)
				break
			}
		}
	}
}
