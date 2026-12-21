package desktop

import (
	"fmt"
	"log/slog"
	"time"
	"unsafe"
)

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
	if u.sellerEditor != nil {
		a.drawSellers()
		return
	}
	if u.stash != nil {
		a.drawStash()
		return
	}
	if it.Base == "" {
		u.text(margin, 44, width-2*margin, 34, 1, white, a.clientLanguage.Text("Copy unavailable", "Не удалось прочитать предмет"), false)
		u.text(margin, 80, width-2*margin, 42, 0, red, u.status, false)
		u.text(margin, h-46, width-2*margin, 26, 0, dim, a.clientLanguage.Text("Hover an item (EN / RU) and press ", "Наведи на предмет (RU / EN) и нажми ")+a.shortcuts().Price.String(), false)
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
