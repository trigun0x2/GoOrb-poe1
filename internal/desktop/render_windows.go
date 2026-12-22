package desktop

import (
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
	u.canvas.release()
}
func (u *overlay) prepare(dpi, height int) {
	if u.dpi == dpi && u.bufferHeight == height {
		return
	}
	u.release()
	u.init(dpi)
	u.resizeBuffer(u.px(width), height)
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

func (a *application) draw() {
	u := &a.ui
	w, h := u.panelWidth(), u.height()
	it := u.search.Item
	u.fill(0, 0, w+1, h, lineColor)
	u.fill(1, 1, w-2, h-2, dark)
	u.fill(1, 1, w-2, 33, panel)
	a.drawTitle()
	if u.stash != nil {
		a.drawStash()
		return
	}
	if it.Base == "" {
		u.text(margin, 44, width-2*margin, 34, 1, white, a.clientLanguage.Text("Copy unavailable", "Не удалось прочитать предмет"), false)
		u.text(margin, 80, width-2*margin, 42, 0, red, u.status, false)
		if key := a.shortcuts().priceHint(); key != "" {
			u.text(margin, h-46, width-2*margin, 26, 0, dim, a.clientLanguage.Text("Hover an item (EN / RU) and press ", "Наведи на предмет (RU / EN) и нажми ")+key, false)
		}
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
		if u.menu != noMenu {
			a.drawPriceMenu()
		}
		return
	}
	a.drawFilters()

	top := u.tradeTop()
	u.fill(margin, top, width-2*margin, 1, lineColor)
	status := a.listingStatus()
	right := listingLeft - 6
	if u.scrollable() {
		right = scrollLeft - 4
	}
	u.text(margin, top, 56, barHeight, 7, white, it.Language.Text("Prices", "Цены"), false)
	if status.title != "" {
		u.text(margin+60, top, right-margin-60, barHeight, 6, status.color, status.badge, false)
	}
	u.drawMenuButton(listingMenu)
	u.drawMenuButton(currencyMenu)
	if u.scrollable() {
		for i, label := range []string{"↑", "↓"} {
			x := scrollLeft + i*scrollWidth
			u.fill(x, top+7, scrollWidth-3, barHeight-14, panel)
			u.text(x, top+7, scrollWidth-3, barHeight-14, symbolFont, white, label, true)
		}
	}
	u.rounded(tradeLeft, top+7, tradeWidth, modeHeight, lineColor)
	u.text(tradeLeft, top+7, tradeWidth-14, modeHeight, 5, white, it.Language.Text("Trade", "Трейд"), true)
	u.text(tradeLeft+tradeWidth-20, top+7, 16, modeHeight, symbolFont, white, "↗", true)
	a.drawPrices(top+barHeight, status)
	a.drawLimits()
	if u.menu != noMenu {
		a.drawPriceMenu()
		return
	}
	if u.hovered >= 0 {
		for _, l := range u.lines {
			if l.index == u.hovered && l.tooltip {
				u.drawFullLabel(l)
				break
			}
		}
	}
}
