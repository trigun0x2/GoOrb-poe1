package desktop

import (
	"log/slog"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"golang.org/x/sys/windows"
)

const (
	pinRows           = 6
	pinChrome         = titleHeight + 52 // column headings and footer
	exchangePinWidth  = 292
	exchangePinHeight = 128
)

func pinHeight(rows int) int {
	// Leave room for a two-line status even when the result set is empty.
	return pinChrome + max(2, min(pinRows, rows))*listingHeight
}

func (p *application) fitListings(rows int) {
	u := &p.ui
	if u.userSized {
		return
	}
	height := int32(u.px(pinHeight(rows)))
	b := u.box
	if b.Bottom-b.Top == height {
		return
	}
	bounds, _ := screen(point{b.Left, b.Top})
	top := min(b.Top, bounds.Bottom-height)
	if ok, _, _ := setWindowPos.Call(p.hwnd, 0, uintptr(b.Left), uintptr(top), uintptr(b.Right-b.Left), uintptr(height), 0x14); ok != 0 {
		u.box.Top, u.box.Bottom = top, top+height
	}
}

func (u *overlay) pinMinimum() point {
	w, h := 352, pinHeight(2)
	if u.exchange != "" {
		w, h = 252, 112
	}
	return point{int32(u.px(w)), int32(u.px(h))}
}

// HTLEFT through HTBOTTOMRIGHT let Windows handle capture, cursors and sizing.
func (u *overlay) resizeHit(p point) uintptr {
	b := u.box
	if u.stash != nil || !containsPoint(b, p) {
		return 0
	}
	d := int32(u.px(5))
	left, right := p.x < b.Left+d, p.x >= b.Right-d
	top, bottom := p.y < b.Top+d, p.y >= b.Bottom-d
	switch {
	case top && left:
		return 13
	case top && right:
		return 14
	case bottom && left:
		return 16
	case p.x >= b.Right-int32(u.px(15)) && p.y >= b.Bottom-int32(u.px(15)):
		return 17
	case left:
		return 10
	case right:
		return 11
	case top:
		return 12
	case bottom:
		return 15
	}
	return 0
}

func (p *application) resizePin() {
	u := &p.ui
	var b rect
	if ok, _, _ := getWindowRect.Call(p.hwnd, uintptr(unsafe.Pointer(&b))); ok == 0 || b.Right <= b.Left || b.Bottom <= b.Top {
		return
	}
	u.box = b
	u.resizeBuffer(int(b.Right-b.Left), int(b.Bottom-b.Top))
	p.prices.scroll = min(p.prices.scroll, max(0, len(p.prices.hits)-p.listingRows()))
	p.redraw()
}

func (a *application) root() *application {
	if a.parent != nil {
		return a.parent
	}
	return a
}

func (u *overlay) titleButtons() (refresh, pin, close int) {
	shift := u.panelWidth() - width
	return refreshLeft + shift, pinLeft + shift, closeLeft + shift
}

func (u *overlay) titleHit(p point) bool {
	refresh, _, _ := u.titleButtons()
	return containsPoint(u.box, p) && p.y-u.box.Top < int32(u.px(titleHeight)) && p.x-u.box.Left < int32(u.px(refresh))
}

func (u *overlay) modeLabel() string {
	tr := u.search.Item.Language.Text
	switch u.search.Mode {
	case trade.Instant:
		return tr("Instant", "Инста")
	case trade.Available:
		return tr("Both", "Оба")
	default:
		return tr("Online", "Онлайн")
	}
}

func (a *application) drawTitle() {
	u := &a.ui
	it := u.search.Item
	refreshLeft, pinLeft, closeLeft := u.titleButtons()
	u.text(closeLeft, 0, 38, titleHeight, 1, dim, "×", true)
	if u.stash != nil {
		u.text(margin, 0, 92, titleHeight, 4, white, "GoOrb", false)
		u.text(102, 0, refreshLeft-106, titleHeight, 5, dim, a.root().shortcuts().Regex.String(), true)
		if u.stash.fields[0] == 0 {
			a.drawPinButton(pinLeft)
		}
		return
	}
	if a.parent == nil {
		size := uintptr(u.px(20))
		drawIcon.Call(u.dc, uintptr(u.px(12)), uintptr(u.px(7)), a.tray.icon, size, size, 0, 0, 3)
		u.text(39, 0, 62, titleHeight, 4, white, "GoOrb", false)
		if u.binding == nil && u.sellerEditor == nil {
			u.text(102, 0, refreshLeft-106, titleHeight, 5, dim, a.leagues.Name(), true)
		}
	} else {
		// Drag grip, item name and the league captured when the window was pinned.
		for x := 11; x <= 16; x += 5 {
			for y := 11; y <= 21; y += 5 {
				u.fill(x, y, 2, 2, dim)
			}
		}
		name := it.DisplayName
		if name == "" {
			name = it.DisplayBase
		}
		if name == "" {
			name = it.Base
		}
		if u.exchange != "" && u.textWidth(3, name) > refreshLeft-32 {
			if symbol := currencyFor(u.exchange); symbol.image != "" {
				name = symbol.label
			}
		}
		u.text(28, 1, refreshLeft-32, 18, 3, gold, name, false)
		u.text(28, 18, refreshLeft-32, 14, 6, dim, a.leagues.Name(), false)
	}
	if it.Base == "" {
		return
	}
	// Segoe MDL2 Assets: Refresh, Pin, Unpin.
	tint := uintptr(mint)
	if a.cancelOffers != nil || u.exchange != "" && a.root().exchange.loading {
		tint = listingBlue
	} else if !a.offerLimit().Until.IsZero() {
		tint = dim
	}
	u.text(refreshLeft, 0, 34, titleHeight, actionFont, tint, "\ue72c", true)
	a.drawPinButton(pinLeft)
}

func (a *application) drawPinButton(pinLeft int) {
	u := &a.ui
	if a.parent != nil {
		u.rounded(pinLeft+3, 4, 27, 25, mint)
		u.text(pinLeft, 0, 34, titleHeight, actionFont, dark, "\ue77a", true)
	} else {
		u.text(pinLeft, 0, 34, titleHeight, actionFont, white, "\ue718", true)
	}
}

func (a *application) refreshPrices() {
	a.ui.status = idleStatus
	if a.ui.exchange != "" {
		a.root().startExchange(true)
		return
	}
	killTimer.Call(a.hwnd, timerHover)
	a.loadListings(true)
}

// Keep the inventory alignment when possible and try either side of existing
// pins before allowing overlap on a crowded screen.
func (a *application) avoidPins(bounds rect) {
	b := a.ui.box
	w, h := b.Right-b.Left, b.Bottom-b.Top
	fits := func(c rect) bool {
		if c.Left < bounds.Left || c.Right > bounds.Right || c.Top < bounds.Top || c.Bottom > bounds.Bottom {
			return false
		}
		for _, p := range a.root().pins {
			r := p.ui.box
			if c.Left < r.Right && c.Right > r.Left && c.Top < r.Bottom && c.Bottom > r.Top {
				return false
			}
		}
		return true
	}
	if fits(b) {
		return
	}
	gap := int32(a.ui.px(8))
	for _, p := range a.root().pins {
		r := p.ui.box
		left, right := r.Left-w-gap, r.Right+gap
		if a.copyOrigin.x < bounds.Left+(bounds.Right-bounds.Left)/2 {
			left, right = right, left
		}
		for _, pos := range []point{{left, b.Top}, {right, b.Top}, {b.Left, r.Bottom + gap}, {b.Left, r.Top - h - gap}} {
			if a.ui.stash != nil && pos.y != b.Top {
				continue
			}
			c := rect{Left: pos.x, Top: pos.y, Right: pos.x + w, Bottom: pos.y + h}
			if fits(c) {
				a.ui.box = c
				return
			}
		}
	}
}

// Move the current rows and any search in progress without requesting it twice.
// The worker still delivers to the root by its unique sequence number.
func (a *application) moveListingsTo(dst *application) {
	dst.prices = a.prices
	dst.prices.hover, dst.prices.loading = false, false
	dst.prices.scroll = min(dst.prices.scroll, max(0, len(dst.prices.hits)-dst.listingRows()))
	if a.cancelOffers != nil {
		killTimer.Call(a.hwnd, timerOffers)
		dst.cancelOffers, dst.offerSeq = a.cancelOffers, a.offerSeq
		a.cancelOffers, a.offerSeq = nil, 0
		setTimer.Call(dst.hwnd, timerOffers, 250, 0)
	}
}

func (a *application) pin() {
	u := &a.ui
	if u.stash == nil && u.exchange == "" {
		if _, err := u.search.URL(a.leagues.Name()); err != nil {
			a.prices.filterError = err.Error()
			return
		}
	}
	var module windows.Handle
	err := windows.GetModuleHandleEx(2, nil, &module)
	if err != nil {
		slog.Error("get window module", "error", err)
		return
	}
	// WS_THICKFRAME provides native sizing. The entire popup stays client area.
	style := uintptr(0x82040000)
	if u.stash != nil {
		style = 0x82000000
	}
	h, _, e := createWindow.Call(0x08000088, uintptr(unsafe.Pointer(wide("GoOrbOverlay"))), uintptr(unsafe.Pointer(wide("GoOrb · Pin"))), style, 0, 0, 1, 1, 0, 0, uintptr(module), 0)
	if h == 0 {
		slog.Error("create pin", "error", e)
		return
	}
	p := &application{
		parent: a, hwnd: h, cfg: a.cfg, demo: a.demo, leagues: config.Leagues{Selected: a.leagues.Name()},
		offerClient: a.offerClient, marketContext: a.marketContext, copyOrigin: a.copyOrigin,
		ui: overlay{search: u.search, column: u.column, exchange: u.exchange, stash: u.stash, box: u.box, visible: true, hovered: -1},
	}
	pw, ph := u.px(width), u.px(pinHeight(len(a.prices.hits)))
	if u.stash != nil {
		ph = u.px(stashHeight)
	} else if u.exchange != "" {
		pw, ph = u.px(exchangePinWidth), u.px(exchangePinHeight)
	}
	p.ui.prepare(u.dpi, ph)
	p.ui.box.Right = p.ui.box.Left + int32(pw)
	p.ui.box.Bottom = p.ui.box.Top + int32(ph)
	bounds, _ := screen(point{u.box.Left, u.box.Top})
	p.avoidPins(gameArea(a.game, bounds, p.copyOrigin))
	if a.pins == nil {
		a.pins = make(map[uintptr]*application)
	}
	a.pins[h] = p
	b := p.ui.box
	if ok, _, err := setWindowPos.Call(h, ^uintptr(0), uintptr(b.Left), uintptr(b.Top), uintptr(pw), uintptr(ph), 0x70); ok == 0 {
		slog.Error("show pin", "error", err)
		p.closePin()
		return
	}
	if u.stash != nil {
		u.stash = nil
	} else {
		a.moveListingsTo(p)
	}
	a.hide()
	if p.ui.stash == nil && p.ui.exchange == "" && p.prices.link == "" {
		p.showCachedOffers()
		p.loadListings(false)
	}
	p.redraw()
}

func (p *application) closePin() {
	p.ui.visible = false
	if p.ui.stash != nil {
		p.ui.stash.closeEditors()
	}
	p.resetPrices()
	p.ui.release()
	destroyWindow.Call(p.hwnd)
	delete(p.parent.pins, p.hwnd)
}

func (p *application) unpin() {
	a := p.parent
	delete(a.pins, p.hwnd)
	if p.ui.stash != nil {
		a.hide()
		a.ui.stash, p.ui.stash = p.ui.stash, nil
		a.generation++
		a.showPanel(cursor())
		p.closePin()
		return
	}
	a.copyOrigin = p.copyOrigin
	a.display(p.ui.search, idleStatus)
	if a.ui.visible && a.leagues.Name() == p.leagues.Name() {
		p.moveListingsTo(a)
		a.redraw()
	}
	p.closePin()
}
