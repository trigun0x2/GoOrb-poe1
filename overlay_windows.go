package main

import (
	"fmt"
	"log/slog"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"golang.org/x/sys/windows"
)

const (
	width       = 460 // EE2 price window, 28.75rem at 16px
	header      = 126
	rowHeight   = 60
	footer      = 172
	margin      = 16
	fieldMin    = fieldMax - fieldWidth - 1
	fieldMax    = width - margin - fieldWidth
	fieldWidth  = 48
	modeTop     = 94
	modeHeight  = 24
	modeWidth   = 64
	leagueLeft  = 100
	closeLeft   = width - 38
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
	exchange                        string
	status                          string
	visible, tracking               bool
	collapsed, showHidden, showMods bool
	lines                           []filterLine
	extra, more                     bool
	hovered                         int
	dpi, offset                     int
	bufferHeight                    int
	drag                            sliderDrag
	box                             rect
	edit                            uintptr
	field                           *string
	fonts                           [symbolFont + 1]uintptr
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

func (u *overlay) tradeHit(x, y int) bool {
	return x >= tradeLeft && x < tradeLeft+tradeWidth && y >= u.tradeTop()+7 && y < u.tradeTop()+barHeight-7
}

func (u *overlay) layout(p point, area rect, dpi int) {
	w, h := int(area.Right-area.Left), int(area.Bottom-area.Top)
	dpi = max(1, min(dpi, w*96/width, h*96/(header+footer+rowHeight)))
	if u.exchange != "" {
		dpi = max(1, min(dpi, h*96/exchangeHeight))
	}
	u.prepare(dpi, h)

	pw := int32(u.px(width))
	x := panelX(area, p, pw)
	u.box = rect{Left: x, Top: area.Top, Right: x + pw, Bottom: area.Bottom}
	u.arrangeFilters()
	if u.search.Item.Base == "" || u.exchange != "" {
		height := 190
		if u.exchange != "" {
			height = exchangeHeight
		}
		ph := int32(u.px(height))
		u.box.Top = max(area.Top, min(p.y-int32(u.px(32)), area.Bottom-ph))
		u.box.Bottom = u.box.Top + ph
	}
	if u.search.Item.Base == "" {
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
	a.display(trade.New(it), idleStatus)
	slog.Debug("text to paint", "duration", time.Since(start))
	a.rememberLanguage(it.Language)
}
func (a *application) showError(message string) {
	a.display(trade.Search{}, message)
}
func (a *application) display(s trade.Search, status string) {
	u := &a.ui
	a.stopApproach()
	u.tracking = false
	a.resetPrices()
	u.cancelDrag()
	u.finishEdit(false)
	a.generation++
	u.search = s
	u.exchange = market.ExchangeItem(s.Item)
	if u.exchange != "" {
		a.startExchange()
	}
	u.status = status
	u.offset = 0
	u.collapsed, u.showHidden, u.showMods = false, false, false
	p := cursor()
	if a.game != 0 && s.Item.Base != "" {
		p = a.copyOrigin
	}
	a.prices.origin = p
	bounds, dpi := screen(p)
	bounds = gameArea(a.game, bounds, p)
	u.layout(p, bounds, dpi)
	if !a.demo && !containsPoint(u.box, p) {
		if err := a.beginApproach(); err != nil {
			slog.Warn("cursor tracking unavailable", "error", err)
			u.placeAtCursor(p, bounds)
		}
	}
	b := u.box
	u.visible = true
	if ok, _, e := setWindowPos.Call(a.hwnd, ^uintptr(0), uintptr(b.Left), uintptr(b.Top), uintptr(b.Right-b.Left), uintptr(b.Bottom-b.Top), 0x50); ok == 0 {
		slog.Error("show overlay", "error", e)
		a.hide()
		return
	}
	a.redraw()
	updateWindow.Call(a.hwnd)
	a.track(0)
}
func (a *application) hide() {
	u := &a.ui
	if !u.visible {
		return
	}
	u.visible = false
	a.stopApproach()
	a.resetPrices()
	u.cancelDrag()
	u.finishEdit(false)
	u.tracking = false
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
func (a *application) track(left uintptr) {
	u := &a.ui
	u.tracking = false
	if !u.visible || a.demo || u.drag.row != nil {
		return
	}
	p, b := cursor(), u.box
	if !containsPoint(b, p) {
		if a.approachHook != 0 {
			return
		}
		a.hide()
		return
	}
	a.stopApproach()
	t := tracking{size: uint32(unsafe.Sizeof(tracking{})), flags: 2, hwnd: a.hwnd}
	packed := uintptr(uint32(p.x)) | uintptr(uint32(p.y))<<32
	if target, _, _ := windowAt.Call(packed); target != a.hwnd {
		if target == 0 || target != u.edit {
			a.hide()
			return
		}
		t.hwnd = target
	}
	// TrackMouseEvent can post WM_MOUSELEAVE immediately (e.g. another
	// window has capture). Never rearm the same target from its own leave.
	if t.hwnd == left {
		return
	}
	ok, _, _ := mouseTrack.Call(uintptr(unsafe.Pointer(&t)))
	u.tracking = ok != 0
}
func (a *application) scroll(delta int) {
	u := &a.ui
	if !u.visible || u.drag.row != nil || u.exchange != "" {
		return
	}
	if a.prices.hover {
		step := 1
		if delta > 0 {
			step = -1
		}
		a.prices.scroll = max(0, min(a.prices.scroll+step, len(a.prices.hits)-u.listingRows()))
		if step > 0 && a.prices.scroll+u.listingRows() >= len(a.prices.hits) && a.prices.offers.More() {
			a.requestOffers(true)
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
	a.finishEdit(true)
	defer a.redraw()
	if y < 34 && x >= closeLeft {
		if a.demo {
			postQuit.Call(0)
		} else {
			a.hide()
		}
		return
	}
	if u.search.Item.Base == "" {
		return
	}
	if u.exchange != "" {
		a.clickExchange(x, y)
		return
	}
	top := u.tradeTop()
	u.status = idleStatus
	statusHit := x >= margin && x < margin+statusWidth && y >= top+7 && y < top+barHeight-7
	modeHit := y >= modeTop && y < modeTop+modeHeight && x >= margin && x < margin+modeWidth*2
	if modeHit || statusHit {
		a.clearOffers()
	}
	switch {
	case modeHit:
		u.search.SetExact(x >= margin+modeWidth)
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
		u.search.Instant = !u.search.Instant
	case u.scrollable() && y >= top+7 && y < top+barHeight-7 && x >= scrollLeft && x < scrollLeft+2*scrollWidth:
		if x < scrollLeft+scrollWidth {
			a.scroll(1)
		} else {
			a.scroll(-1)
		}
	}
}

const listingHeight = 23

func (u *overlay) listingRows() int {
	return max(1, (u.height()-u.tradeTop()-barHeight-52)/listingHeight)
}
func (a *application) drawPrices(y int, status listingStatus) {
	u, p := &a.ui, &a.prices
	const listed = 154
	const seller = 245
	lang := u.search.Item.Language
	if p.hover {
		u.fill(margin, y, width-2*margin, 25, 0x354054)
	}
	u.text(margin+6, y, listed-margin-6, 25, 5, white, lang.Text("Price", "Цена"), false)
	u.text(listed, y, seller-listed, 25, 5, white, lang.Text("Listed", "Выставлен"), false)
	u.text(seller, y, width-margin-seller, 25, 5, white, lang.Text("Seller", "Продавец"), false)
	u.fill(margin, y+25, width-2*margin, 1, lineColor)
	if len(p.hits) == 0 || u.status != "" || p.filterError != "" {
		for i := 0; i < u.listingRows(); i += 2 {
			u.fill(margin, y+27+i*listingHeight, width-2*margin, listingHeight, 0x354053)
		}
		top := y + 27
		if status.hint != "" {
			u.fill(margin, top, width-2*margin, 2*listingHeight, 0x354053)
			u.text(margin+6, top+listingHeight, width-2*margin-12, listingHeight, 6, dim, status.hint, false)
		}
		u.text(margin+6, top, width-2*margin-12, listingHeight, 5, status.color, status.title, false)
		return
	}
	for i, lot := range p.hits[p.scroll:] {
		if i >= u.listingRows() {
			break
		}
		top := y + 27 + i*listingHeight
		if i%2 == 0 {
			u.fill(margin, top, width-2*margin, listingHeight, 0x343e50)
		}
		price := fmt.Sprintf("%g %s", lot.Amount, lot.Currency)
		u.text(margin+4, top, listed-margin-5, listingHeight, 5, white, price, false)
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
		u.text(listed, top, seller-listed, listingHeight, 0, dim, age, false)
		u.text(seller, top, width-margin-seller, listingHeight, 0, white, lot.Seller, false)
	}
	end := min(p.scroll+u.listingRows(), len(p.hits))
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
	u.text(margin, y+28+(end-p.scroll)*listingHeight, width-margin*2, 22, 2, tint, fmt.Sprintf(lang.Text("%d–%d of %d  ·  %s", "%d–%d из %d  ·  %s"), p.scroll+1, end, len(p.hits), source), false)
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
		u.text(150, modeTop, width-150-margin, 24, 6, dim, note, true)
		return
	}
	u.text(150, modeTop, 91, 24, 4, 0xffdf80, fmt.Sprintf("%.5g ex", p.quote.Price), false)
	u.text(241, modeTop, 75, 24, 2, dim, "PoE2Scout", false)
	if len(p.quote.History) > 0 {
		prev := p.quote.History[0]
		change := (p.quote.Price/prev.Price - 1) * 100
		color := uintptr(0x9fd6be)
		if change < 0 {
			color = red
		}
		u.text(width-margin-101, modeTop, 101, 24, 2, color, fmt.Sprintf("%+.1f%% · %s", change, prev.Time.Format("02.01")), false)
	}
}

func (a *application) startEdit(field *string, x, y int, fallback string) {
	u := &a.ui
	value := *field
	if value == "" {
		value = fallback
	}
	setForeground.Call(a.hwnd)
	w := fieldWidth
	if u.exchange != "" {
		w = exchangeFieldWidth
	}
	edit, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("EDIT"))), uintptr(unsafe.Pointer(wide(value))), 0x50800081, uintptr(u.px(x)), uintptr(u.px(y)), uintptr(u.px(w)), uintptr(u.px(28)), a.hwnd, 0, 0, 0)
	if edit == 0 {
		slog.Error("create edit", "error", err)
		return
	}
	u.edit, u.field = edit, field
	sendMessage.Call(edit, 0x30, u.fonts[3], 1)
	sendMessage.Call(edit, 0xc5, 12, 0)
	setFocus.Call(edit)
	sendMessage.Call(edit, 0xb1, 0, ^uintptr(0))
}
func (u *overlay) finishEdit(commit bool) {
	if u.edit == 0 {
		return
	}
	edit := u.edit
	u.edit = 0
	if commit {
		var buf [16]uint16
		getText.Call(edit, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		*u.field = windows.UTF16ToString(buf[:])
	}
	u.field = nil
	destroyWindow.Call(edit)
}

func (u *overlay) release() {
	if u.dc != 0 {
		selectObject.Call(u.dc, u.old)
		deleteObject.Call(u.bmp)
		deleteDC.Call(u.dc)
		u.dc = 0
	}
	for i, f := range u.fonts {
		if f != 0 {
			deleteObject.Call(f)
			u.fonts[i] = 0
		}
	}
}
func (u *overlay) prepare(dpi, height int) {
	if u.dpi == dpi && u.bufferHeight == height {
		return
	}
	u.release()
	u.dpi = dpi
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
		u.bmp, _, _ = bitmap.Call(dc, uintptr(u.px(width)), uintptr(u.bufferHeight))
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
		u.fill(margin-4, d.top, width-2*margin+8, rowHeight, dark)
		u.drawRow(*u.lineAt(d.top))
	} else {
		a.draw()
	}
	bitBlt.Call(dc, 0, 0, uintptr(u.px(width)), uintptr(u.box.Bottom-u.box.Top), u.dc, 0, 0, 0x00cc0020)
}

const (
	white     = 0xedf2f7
	dim       = 0xcbd5e0
	red       = 0xff6368
	dark      = 0x2d3748
	panel     = 0x1a202c
	lineColor = 0x4a5568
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
	h := u.height()
	it := u.search.Item
	u.fill(0, 0, width, h, lineColor)
	u.fill(1, 1, width-2, h-2, dark)
	u.fill(1, 1, width-2, 33, panel)
	iconSize := uintptr(u.px(20))
	drawIcon.Call(u.dc, uintptr(u.px(12)), uintptr(u.px(7)), a.tray.icon, iconSize, iconSize, 0, 0, 3)
	u.text(39, 0, 62, 34, 4, white, "GoOrb", false)
	u.text(closeLeft, 0, 38, 34, 1, dim, "×", true)
	if it.Base == "" {
		u.text(margin, 44, width-2*margin, 34, 1, white, a.clientLanguage.Text("Copy unavailable", "Не удалось прочитать предмет"), false)
		u.text(margin, 80, width-2*margin, 42, 0, red, u.status, false)
		u.text(margin, h-46, width-2*margin, 26, 0, dim, a.clientLanguage.Text("Hover an item (EN / RU) and press ", "Наведи на предмет (RU / EN) и нажми ")+a.cfg.Hotkey, false)
		return
	}
	u.text(leagueLeft, 0, closeLeft-leagueLeft-10, 34, 5, 0xa0aec0, a.leagueName(), true)
	if u.exchange != "" {
		a.drawExchange()
		return
	}
	a.drawFilters()
	top := u.tradeTop()
	u.fill(margin, top, width-2*margin, 1, lineColor)
	listingType := it.Language.Text("Online", "Онлайн")
	if u.search.Instant {
		listingType = it.Language.Text("Instant", "Сразу")
	}
	u.text(margin, top+7, 18, barHeight-14, symbolFont, dim, "⇄", true)
	u.text(margin+20, top+7, statusWidth-20, barHeight-14, 5, dim, listingType, false)
	status := a.listingStatus()
	left := margin + statusWidth + 10
	u.fill(left, top+17, 6, 6, status.color)
	u.text(left+12, top, scrollLeft-left-12, barHeight, 5, status.color, status.badge, false)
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
	if u.hovered >= 0 {
		for _, l := range u.lines {
			if l.index == u.hovered {
				u.drawFullLabel(l)
				break
			}
		}
	}
}
