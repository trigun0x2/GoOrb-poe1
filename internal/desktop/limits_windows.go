package desktop

import (
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
)

const (
	limitBarHeight  = 32
	limitLineHeight = 24
	limitYellow     = 0xffd857
	limitChrome     = 94
	limitMaxRows    = 12
	limitSideWidth  = 362
)

func (a *application) snapshots() [3]market.RateSnapshot {
	root := a.root()
	return [3]market.RateSnapshot{
		root.offerClient.Limits(market.RateSearch),
		root.offerClient.Limits(market.RateFetch),
		root.exchange.client.Limits(market.RateExchange),
	}
}

func limitLines(snapshots [3]market.RateSnapshot) int {
	n := 0
	for _, s := range snapshots {
		n += max(1, len(s.Windows))
	}
	return n
}

func (a *application) setLimitMode(attached bool) {
	prefs := a.leagues
	prefs.ShowRateLimit = attached
	a.applyLeagues(prefs)
	if a.ui.visible && a.ui.search.Item.Base != "" {
		a.showPanel(a.prices.origin)
	}
}

// Both cards share one strip of the main HWND, in client pixels.
func (u *overlay) sideBox() rect {
	r := u.limitSide
	if r == (rect{}) {
		return u.compareSide
	}
	if u.compareSide != (rect{}) {
		r.Top = u.compareSide.Top
	}
	return r
}

func (u *overlay) mainInset() int {
	if r := u.sideBox(); r.Left == 0 {
		return int(r.Right)
	}
	return 0
}

func (u *overlay) mainBox(window rect) rect {
	r := u.sideBox()
	if r.Left == 0 {
		window.Left += r.Right
	} else {
		window.Right -= r.Right - r.Left
	}
	return window
}

func (u *overlay) windowBox() rect {
	b := u.box
	r := u.sideBox()
	b.Left -= int32(u.mainInset())
	b.Right = b.Left + (u.box.Right - u.box.Left) + (r.Right - r.Left)
	return b
}

func (u *overlay) layoutSide(x int32, lines int) {
	u.limitSide, u.compareSide = rect{}, rect{}
	bottom := u.box.Bottom - u.box.Top
	right := x + int32(u.px(limitSideWidth))
	if lines > 0 {
		height := limitChrome + limitBarHeight + min(limitMaxRows, lines)*limitLineHeight
		if u.compared != nil {
			height = min(height, u.height()-compareMinHeight)
		}
		top := max(0, bottom-int32(u.px(height)))
		u.limitSide = rect{Left: x, Top: top, Right: right, Bottom: bottom}
		bottom = top
	}
	if u.compared != nil {
		h := compareChrome + len(u.compareLines)*compareLineHeight
		u.compareSide = rect{Left: x, Top: max(0, bottom-int32(u.px(h))), Right: right, Bottom: bottom}
	}
}

func (u *overlay) attachSide(bounds rect, origin point, lines int) {
	w := int32(u.px(limitSideWidth))
	main := u.box.Right - u.box.Left
	x := main
	left, right := u.box.Left-bounds.Left, bounds.Right-u.box.Right
	// Prefer the side away from the inventory when both sides fit.
	useLeft := origin.x > bounds.Left+(bounds.Right-bounds.Left)/2
	if min(left, right) < w {
		useLeft = left > right
	}
	if useLeft {
		x = 0
		u.box.Left = max(u.box.Left, bounds.Left+w)
		u.box.Right = u.box.Left + main
	} else {
		u.box.Right = min(u.box.Right, bounds.Right-w)
		u.box.Left = u.box.Right - main
	}
	u.layoutSide(x, lines)
}

// Clip away the unused space above the side panel so the game still receives
// clicks there. Windows takes ownership of the combined region on success.
func (a *application) applySideRegion() bool {
	u := &a.ui
	r := u.sideBox()
	if r == (rect{}) {
		ok, _, _ := setWindowRgn.Call(a.hwnd, 0, 0)
		return ok != 0
	}
	left := uintptr(u.mainInset())
	body, _, _ := createRectRgn.Call(left, 0, left+uintptr(u.box.Right-u.box.Left), uintptr(r.Bottom))
	if body == 0 {
		return false
	}
	side, _, _ := createRectRgn.Call(uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
	if side != 0 {
		combined, _, _ := combineRgn.Call(body, body, side, 2) // RGN_OR
		deleteObject.Call(side)
		if combined != 0 {
			if ok, _, _ := setWindowRgn.Call(a.hwnd, body, 1); ok != 0 {
				return true
			}
		}
	}
	deleteObject.Call(body)
	return false
}

func (a *application) resizeLimitSide() {
	u := &a.ui
	if u.limitSide == (rect{}) {
		return
	}
	old, card := u.limitSide, u.compareSide
	u.layoutSide(old.Left, limitLines(a.snapshots()))
	if old != u.limitSide {
		if !a.applySideRegion() {
			u.limitSide, u.compareSide = old, card
			slog.Warn("could not resize request limits")
		}
	}
}

func limitColor(percent int) uintptr {
	switch {
	case percent < 0:
		return dim
	case percent >= 90:
		return red
	case percent >= 70:
		return limitYellow
	default:
		return mint
	}
}

func usage(w market.RateWindow, age time.Duration) int {
	// Local estimates cannot see other apps sharing this IP between responses.
	if age >= w.Period || w.Limit == 0 {
		return -1
	}
	return int(uint64(w.Used) * 100 / uint64(w.Limit))
}

func limitSummary(s market.RateSnapshot, now time.Time) (string, uintptr) {
	if left := s.RetryUntil.Sub(now); left > 0 {
		return fmt.Sprintf("%.0fs", math.Ceil(left.Seconds())), red
	}
	highest := -1
	for _, w := range s.Windows {
		highest = max(highest, usage(w, now.Sub(s.Observed)))
	}
	if highest < 0 {
		return "—", dim
	}
	return fmt.Sprintf("%d%%", highest), limitColor(highest)
}

func limitPeriod(period time.Duration) string {
	if period%time.Hour == 0 {
		return fmt.Sprintf("%dh", period/time.Hour)
	}
	if period%time.Minute == 0 {
		return fmt.Sprintf("%dm", period/time.Minute)
	}
	return strings.Replace(period.String(), "h0m", "h", 1)
}

func (a *application) drawLimits() {
	if a.ui.limitBar == 0 {
		return
	}
	a.drawLimitBar(time.Now(), a.snapshots())
}

func (a *application) drawLimitBar(now time.Time, snapshots [3]market.RateSnapshot) {
	u := &a.ui
	tr := a.language().Text
	names := [3]string{tr("Search", "Поиск"), tr("Fetch", "Лоты"), tr("Exchange", "Обмен")}
	side := u.limitSide != (rect{})
	w, pad, first := width, 22, 108
	bottom := u.height() - limitBarHeight
	if side {
		w, pad, first = limitSideWidth, 12, 12
		h := (int(u.limitSide.Bottom-u.limitSide.Top)*96 + u.dpi - 1) / u.dpi
		bottom = h - limitBarHeight
		u.fill(0, 0, w, h, lineColor)
		u.fill(1, 1, w-2, h-2, dark)
		u.fill(1, 1, w-2, 31, panel)
	}
	u.fill(1, bottom, w-2, limitBarHeight-1, panel)
	u.fill(1, bottom, w-2, 1, lineColor)
	if !side {
		u.text(margin, bottom, 92, limitBarHeight, 6, dim, tr("Rate limits", "Лимиты")+"  ⌃", false)
	}
	for i, s := range snapshots {
		value, fg := limitSummary(s, now)
		x := first + i*115
		u.rounded(x, bottom+12, 7, 7, fg)
		u.text(x+12, bottom, 103, limitBarHeight, 6, fg, names[i]+"  "+value, false)
	}
	if !side && (!u.limitHover || u.edit != 0 || u.drag.row != nil) {
		return
	}
	lines := limitLines(snapshots)
	available := bottom - limitChrome
	if !side {
		available -= titleHeight
	}
	visible := min(lines, max(1, available/limitLineHeight))
	u.limitOffset = min(u.limitOffset, lines-visible)
	h := limitChrome + visible*limitLineHeight
	y := bottom - h
	if side {
		y = 0
	} else {
		u.rounded(8, y, width-16, h, lineColor)
		u.rounded(9, y+1, width-18, h-2, dark)
	}
	u.text(pad, y+5, w/2-pad, 24, 3, white, tr("Request limits", "Лимиты запросов"), false)
	help := tr("Buffer", "Запас") + " +" + a.limitExtraLabel(a.root().leagues.LimitExtra())
	if lines > visible {
		help = fmt.Sprintf(tr("Scroll  %d–%d / %d", "Прокрутка  %d–%d / %d"), u.limitOffset+1, u.limitOffset+visible, lines)
	}
	u.text(w/2, y+5, w/2-pad, 24, 6, dim, help, true)
	for i, label := range []string{"< 70%", "70–89%", "≥ 90%", tr("No data", "Нет данных")} {
		step := (w - 2*pad) / 4
		x := pad + i*step
		fg := [4]uintptr{mint, limitYellow, red, dim}[i]
		u.rounded(x, y+38, 8, 8, fg)
		u.text(x+13, y+31, step-12, 22, 6, fg, label, false)
	}
	y += 58
	u.fill(pad, y, w-2*pad, 1, lineColor)
	y += 5
	line := -u.limitOffset
	for i, s := range snapshots {
		for j := range max(1, len(s.Windows)) {
			line++
			if line <= 0 || line > visible {
				continue
			}
			label, count, period, value := names[i], "—", "—", "—"
			pct := -1
			if len(s.Windows) > 0 {
				w := s.Windows[j]
				label += " · " + w.Rule
				pct = usage(w, now.Sub(s.Observed))
				period = limitPeriod(w.Period)
				if pct >= 0 {
					count = fmt.Sprintf("%d / %d", w.Used, w.Limit)
					value = fmt.Sprintf("%d%%", pct)
				}
			}
			fg := limitColor(pct)
			if len(s.Windows) == 0 && now.Before(s.RetryUntil) {
				value, fg = limitSummary(s, now)
			} else if now.Before(s.ServerUntil) {
				fg = red
			}
			countX := w/3 - 6
			barX := w - pad - 97
			labelColor := uintptr(white)
			if now.Before(s.ServerUntil) {
				labelColor = red
			}
			u.text(pad, y, countX-pad, limitLineHeight, 5, labelColor, label, false)
			u.text(countX, y, 88, limitLineHeight, 3, fg, count, true)
			u.text(countX+88, y, barX-countX-88, limitLineHeight, 5, dim, period, true)
			u.fill(barX, y+10, 47, 5, lineColor)
			if pct > 0 {
				u.fill(barX, y+10, max(1, min(100, pct)*47/100), 5, fg)
			}
			u.text(barX+49, y, 48, limitLineHeight, 6, fg, value, true)
			y += limitLineHeight
		}
	}
	for i, s := range snapshots {
		if now.Before(s.ServerUntil) {
			seconds := int(math.Ceil(s.ServerUntil.Sub(now).Seconds()))
			u.text(pad, y, w-2*pad, 24, 6, red, fmt.Sprintf(tr("%s · Server cooldown · %d s", "%s · Ограничение сервера · %d с"), names[i], seconds), false)
			return
		}
	}
	u.text(pad, y, w-2*pad, 24, 6, dim, tr("Used / limit per period  ·  Red timer = pause", "Запросы / лимит за период  ·  Таймер — пауза"), false)
}
