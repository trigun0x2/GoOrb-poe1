package desktop

import (
	"log/slog"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const (
	width        = 466
	header       = 168
	rowHeight    = 52
	footer       = 168
	margin       = 16
	fieldWidth   = 62
	fieldMax     = width - margin - fieldWidth - 4
	fieldMin     = fieldMax - fieldWidth - 8
	fieldY       = 4
	fieldHeight  = 24
	modeTop      = header - 36
	modeLeft     = width - margin - 4*modeWidth
	modeHeight   = 26
	modeWidth    = 57
	titleHeight  = 34
	closeLeft    = width - 38
	pinLeft      = closeLeft - 34
	refreshLeft  = pinLeft - 34
	tradeWidth   = 72
	currencyLeft = tradeLeft - 96
	listingLeft  = currencyLeft - 98
	tradeLeft    = width - margin - tradeWidth
	barHeight    = 40
	scrollWidth  = 24
	scrollLeft   = listingLeft - 2*scrollWidth - 8
	idleStatus   = ""
)

type overlay struct {
	canvas
	menu                            priceMenu
	menuHot                         priceMenu
	menuRowHot, menuOffset          int
	menuLeagues                     []string
	search                          trade.Search
	stash                           *stashPanel
	exchange                        string
	status                          string
	visible, tracking               bool
	altHidden, restoreMarker        bool
	limitBar, limitOffset           int
	limitHover                      bool
	limitSide                       rect
	collapsed, showHidden, showMods bool
	showMap                         bool
	alternate                       *trade.Search
	lines                           []filterLine
	extra, more                     bool
	filterCount                     string
	hovered                         int
	compared                        *trade.Listing
	column, hoverColumn             *trade.Row
	hoverSource                     *trade.Row
	compareSide                     rect
	compareLines                    []comparisonLine
	compareOffset                   int
	compareHover                    bool
	offset                          int
	userSized                       bool
	drag                            sliderDrag
	hoverSlider                     *trade.Row
	hoverHandle                     boundSide
	box                             rect
	edit                            uintptr
	wheelDelta                      int
	wheelField, exactPeer           *string
	field                           *string
	currencyIcons                   map[iconKey]uintptr
}

func cursor() point {
	var p point
	cursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}
func screen(p point) (rect, int) {
	m, dpi := monitorAt(p)
	return m.bounds, dpi
}
func monitorAt(p point) (monitor, int) {
	packed := uintptr(uint32(p.x)) | uintptr(uint32(p.y))<<32
	h, _, _ := monitorFromPoint.Call(packed, 2)
	m := monitor{size: uint32(unsafe.Sizeof(monitor{}))}
	monitorInfo.Call(h, uintptr(unsafe.Pointer(&m)))
	var dx, dy uint32
	monitorDPI.Call(h, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	if dx == 0 {
		dx = 96
	}
	return m, int(dx)
}
func (u *overlay) height() int { return (int(u.box.Bottom-u.box.Top)*96 + u.dpi - 1) / u.dpi }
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
		if u.stash != nil {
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
		a.showError(a.clientLanguage.Text(err.Error(), "В буфере нет предмета PoE (RU / EN)"))
		return
	}
	search := trade.New(it)
	search.Mode = a.leagues.Mode.Normalize()
	a.display(search, idleStatus)
	if a.ui.visible && a.game != 0 && !a.demo {
		a.marker.show(a.hwnd, a.copyOrigin, a.ui.px(10))
		// Alt may have gone down while waiting for the game clipboard. Ignore
		// it if it belongs to the shortcut that opened this panel.
		if !a.copyWithAlt && pressed(vkAlt) && foreground() == a.game {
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
	if u.stash != nil {
		a.hide()
	}
	u.tracking = false
	a.resetPrices()
	u.cancelDrag()
	u.finishEdit(false)
	a.generation++
	u.closePriceMenu()
	u.search = s

	a.restoreColumn()
	u.exchange = market.ExchangeItem(s.Item)
	if u.exchange != "" {
		a.startExchange(false)
	}
	u.status = status
	u.offset = 0
	u.collapsed, u.showHidden, u.showMods = false, false, false
	u.showMap = true
	u.alternate = nil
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
	u.closePriceMenu()
	u.altHidden, u.restoreMarker = false, false
	a.marker.hide()
	if u.sideBox() != (rect{}) {
		setWindowRgn.Call(a.hwnd, 0, 0)
		u.limitSide, u.compareSide = rect{}, rect{}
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
	u.column, u.hoverColumn, u.hoverSource = nil, nil, nil
	u.wheelField = nil
	u.search = trade.Search{}
	u.alternate = nil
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
