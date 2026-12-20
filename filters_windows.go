package main

import (
	"fmt"
	"sort"
	"strings"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const (
	compactRow     = 40
	thresholdLeft  = width - margin - 88
	controlsHeight = 34
	collapseEnd    = margin + 160
	modsLeft       = width - margin - 100
	labelLeft      = margin + 28
	scopeTop       = modeTop - 43
	levelLeft      = margin + 116
	corruptionLeft = levelLeft + 156
)

// A filter's measured position is shared by drawing, hit testing and scrolling.
type filterLine struct {
	index, top, height      int
	tag, tier               badge
	slider, fields, tooltip bool
}

func (u *overlay) arrangeFilters() {
	u.lines = u.lines[:0]
	u.hovered, u.extra, u.more = -1, false, false
	if u.collapsed || u.exchange != "" || len(u.search.Rows) == 0 {
		return
	}
	limit := u.height() - footer
	y := header
	skip := u.offset
	hasPrimary := false
	for i := range u.search.Rows {
		if u.search.Rows[i].Secondary() {
			u.extra = true
		} else {
			hasPrimary = true
		}
	}
	u.extra = u.extra && hasPrimary
	for i := range u.search.Rows {
		r := &u.search.Rows[i]
		if u.extra && r.Secondary() && !u.showHidden && !r.Enabled {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		line := filterLine{index: i, top: y, height: compactRow, tag: sourceBadge(u.search.Item, r), tier: tierBadge(u.search.Item, r)}
		line.fields = r.Numeric() && !r.Fixed
		if line.fields && u.expanded == r {
			line.height = rowHeight
			line.slider = r.Range == nil || r.Range[0] < r.Range[1] || r.AllowZeroMin
		}
		if y+line.height > limit && len(u.lines) > 0 {
			u.more = true
			break
		}
		u.lines = append(u.lines, line)
		y += line.height
	}
}

func (u *overlay) controlsTop() int {
	if len(u.lines) == 0 {
		return header
	}
	last := u.lines[len(u.lines)-1]
	return last.top + last.height
}

func (u *overlay) tradeTop() int {
	if len(u.search.Rows) == 0 {
		return header
	}
	return u.controlsTop() + controlsHeight
}

func (u *overlay) scrollable() bool { return !u.collapsed && (u.more || u.offset > 0) }

func (u *overlay) lineAt(y int) *filterLine {
	for i := range u.lines {
		l := &u.lines[i]
		if y >= l.top && y < l.top+l.height {
			return l
		}
	}
	return nil
}

func (a *application) clickFilter(x, y int, clear bool) {
	u := &a.ui
	l := u.lineAt(y)
	if l == nil || x < margin-4 {
		return
	}
	r := &u.search.Rows[l.index]
	dy := y - l.top
	onSlider := l.slider && dy >= sliderY-10 && dy <= sliderY+10 && x >= sliderLeft-5 && x <= sliderRight+5
	if !onSlider && x >= width-margin {
		return
	}
	input := u.expanded == r && dy >= fieldY && dy < fieldY+28 && (x >= fieldMin && x < fieldMin+fieldWidth || x >= fieldMax && x < fieldMax+fieldWidth)
	if clear && !input {
		return
	}
	if !r.Available() {
		u.status = u.search.Item.Language.Text("No reliable trade ID for this modifier", "Для свойства нет торгового фильтра")
		return
	}
	if clear {
		a.finishEdit(true)
		u.status = idleStatus
	}
	u.compared = nil
	if l.fields && x >= thresholdLeft && dy < compactRow {
		if u.expanded == r {
			u.expanded = nil
		} else {
			u.expanded = r
			// Keep the opened editor visible even on the last row of a short screen.
			before := 0
			for _, line := range u.lines {
				if line.index == l.index {
					break
				}
				before++
			}
			u.offset += max(0, before-(u.height()-footer-header-rowHeight)/compactRow)
		}
		u.arrangeFilters()
		return
	}
	if dy >= compactRow && !input && !onSlider {
		return
	}
	a.clearOffers()
	u.hovered = -1
	switch {
	case input:
		field, left := &r.Min, fieldMin
		if x >= fieldMax {
			field, left = &r.Max, fieldMax
		}
		if clear {
			*field = ""
			a.redraw()
			return
		}
		r.Enabled = true
		a.startEdit(field, left, l.top+fieldY, r.Default(x >= fieldMax))
	case onSlider:
		r.Enabled = true
		u.drag = newDrag(r, x, l.top)
		captureMouse.Call(a.hwnd)
		u.drag.move(x)
	default:
		r.Enabled = !r.Enabled
	}
}

func (a *application) hoverFilter(x, y int) {
	u := &a.ui
	if !u.visible || len(u.lines) == 0 || u.drag.row != nil {
		return
	}
	x, y = x*96/u.dpi, y*96/u.dpi
	next := -1
	if l := u.lineAt(y); l != nil && l.tooltip && x >= labelLeft && (x < thresholdLeft || !l.fields) && y-l.top < compactRow {
		next = l.index
	}
	if next != u.hovered {
		u.hovered = next
		a.redraw()
	}
}

func (a *application) clickScope(x int) {
	u := &a.ui
	s := &u.search
	switch {
	case x >= margin && x < levelLeft-6 && s.Category() != "":
		s.SameBase = !s.SameBase
	case x >= levelLeft && x < corruptionLeft-6:
		r := s.LevelRow()
		if r == nil {
			return
		}
		r.Enabled = !r.Enabled
		if r.Enabled && r.Min == "" && r.Max == "" {
			r.Min = r.Default(false)
		}
		if u.expanded == r {
			u.expanded = nil
		}
		u.offset = 0
		u.arrangeFilters()
	case x >= corruptionLeft && x < width-margin && s.Item.Rarity != "Currency":
		switch s.Corruption {
		case trade.AnyCorruption:
			s.Corruption = trade.Corrupted
		case trade.Corrupted:
			s.Corruption = trade.Uncorrupted
		case trade.Uncorrupted:
			if s.Item.Corrupted && !s.Item.TwiceCorrupted {
				s.Corruption = trade.NotTwiceCorrupted
			} else {
				s.Corruption = trade.AnyCorruption
			}
		default:
			s.Corruption = trade.AnyCorruption
		}
	default:
		return
	}
	a.clearOffers()
}

func (u *overlay) drawScope() {
	s := &u.search
	tr := s.Item.Language.Text
	button := func(x, w int, label string, on, locked bool) {
		bg, fg := uintptr(panel), uintptr(dim)
		if locked {
			bg = dark
		} else if on {
			bg, fg = selected, mint
		}
		u.rounded(x, scopeTop, w, modeHeight, bg)
		if !locked && x != corruptionLeft {
			u.rounded(x+9, scopeTop+6, 14, 14, fg)
			if on {
				u.text(x+9, scopeTop, 14, modeHeight, symbolFont, dark, "✓", true)
			} else {
				u.rounded(x+10, scopeTop+7, 12, 12, bg)
			}
			x, w = x+22, w-22
		}
		u.text(x, scopeTop, w, modeHeight, 6, fg, label, true)
	}
	base := tr("Same base", "Та же база")
	if s.Item.Rarity == "Unique" {
		base = tr("Unique name", "По имени")
	}
	button(margin, levelLeft-margin-6, base, s.SameBase, s.Category() == "")
	r := s.LevelRow()
	level := tr("iLvl", "Ур. предмета")
	if r == nil {
		level += "  —"
	} else if r.Enabled {
		level = tr("iLvl", "Уровень") + "  " + threshold(r, tr("Any", "Любой"))
	} else {
		level += "  " + r.Default(false)
	}
	button(levelLeft, corruptionLeft-levelLeft-6, level, r != nil && r.Enabled, r == nil)
	state := tr("Any", "Любое")
	switch s.Corruption {
	case trade.Corrupted:
		state = tr("Yes", "Да")
	case trade.Uncorrupted:
		state = tr("No", "Нет")
	case trade.NotTwiceCorrupted:
		state = "≤ 1"
	}
	button(corruptionLeft, width-margin-corruptionLeft, tr("Corrupted", "Осквернение")+" · "+state, s.Corruption != trade.AnyCorruption, s.Item.Rarity == "Currency")
}

func (a *application) drawFilters() {
	u := &a.ui
	it := u.search.Item
	lang := it.Language
	title, base := it.DisplayName, it.DisplayBase
	if base == "" {
		title, base = it.Name, it.Base
	}
	if title == "" || title == base {
		title, base = base, it.DisplayClass
		if base == "" {
			base = it.Class
		}
	}
	if it.Level > 0 {
		base += fmt.Sprintf(lang.Text("  ·  iLvl %d", "  ·  Ур. %d"), it.Level)
	}
	u.text(margin, 40, 290, 30, 1, gold, title, false)
	baseWidth := 290
	if it.Corrupted {
		baseWidth -= 100
		u.text(margin+baseWidth, 67, 100, 21, 6, red, lang.Text("Corrupted", "Осквернено"), true)
	}
	u.text(margin, 67, baseWidth, 21, 2, dim, base, false)
	a.drawEstimate()
	u.drawScope()
	u.fill(1, modeTop-10, width-2, 1, lineColor)
	if u.compared != nil {
		u.text(margin, modeTop, 252, modeHeight, 3, mint, "×  "+lang.Text("Comparing · ", "Сравнение · ")+u.compared.Seller, false)
	} else {
		u.text(margin, modeTop, 170, modeHeight, 3, white, lang.Text("Properties", "Свойства"), false)
	}
	active := false
	for _, r := range u.search.Rows {
		if r.Enabled {
			active = true
			break
		}
	}
	for i, label := range []string{lang.Text("All", "Все"), "±10%", lang.Text("Exact", "Точно")} {
		x := modeLeft + (i-1)*modeWidth
		bg, fg := uintptr(panel), uintptr(dim)
		if i == 0 && !active {
			fg = mint
		}
		if i > 0 && (i == 2) == u.search.Exact {
			bg, fg = white, dark
		}
		u.rounded(x, modeTop, modeWidth-2, modeHeight, bg)
		u.text(x, modeTop, modeWidth-2, modeHeight, 6, fg, label, true)
	}
	for i := range u.lines {
		u.drawRow(&u.lines[i])
	}
	if len(u.search.Rows) == 0 {
		return
	}
	y := u.controlsTop()
	caption := lang.Text("Collapse", "Свернуть")
	if u.collapsed {
		caption = lang.Text("Expand", "Развернуть")
	}
	u.rounded(margin, y+3, collapseEnd-margin, 23, panel)
	u.text(margin, y, collapseEnd-margin-12, 27, 5, dim, caption, true)
	arrow := "⌃"
	if u.collapsed {
		arrow = "⌄"
	}
	u.text(margin+113, y, 20, 27, symbolFont, dim, arrow, true)
	if u.collapsed {
		return
	}
	if u.extra {
		u.drawToggle(collapseEnd+14, y, lang.Text("Hidden", "Скрытые"), u.showHidden)
	}
	u.drawToggle(modsLeft+12, y, lang.Text("Mods", "Моды"), u.showMods)
}

func (u *overlay) drawToggle(x, y int, label string, on bool) {
	c, bg := uintptr(dim), uintptr(dark)
	pos := x + 2
	if on {
		c, bg, pos = white, 0x507491, x+11
	}
	u.fill(x, y+8, 20, 11, c)
	u.fill(x+1, y+9, 18, 9, bg)
	u.fill(pos, y+10, 7, 7, c)
	u.text(x+26, y, 97, 27, 5, c, label, false)
}

func threshold(r *trade.Row, fallback string) string {
	switch {
	case !r.Enabled || r.Min == "" && r.Max == "":
		return fallback
	case r.Min == r.Max:
		return "= " + r.Min
	case r.Max == "":
		return "≥ " + r.Min
	case r.Min == "":
		return "≤ " + r.Max
	default:
		return r.Min + "–" + r.Max
	}
}

func (u *overlay) drawRow(l *filterLine) {
	r := &u.search.Rows[l.index]
	y := l.top
	bg, fg := uintptr(dark), uintptr(white)
	if r.Enabled {
		bg = selected
	}
	u.fill(margin-4, y, width-2*margin+8, compactRow, bg)
	x := margin + 5
	switch {
	case !r.Available():
		fg = dim
		u.text(x, y, 15, compactRow, 3, dim, "–", true)
	case r.Enabled:
		u.rounded(x, y+12, 15, 15, mint)
		u.text(x, y, 15, compactRow, symbolFont, dark, "✓", true)
	default:
		u.rounded(x, y+12, 15, 15, dim)
		u.rounded(x+1, y+13, 13, 13, bg)
	}
	end := width - margin
	if u.compared != nil && r.Numeric() {
		end = thresholdLeft
		value := "—"
		if v, ok := u.compared.Roll(*r); ok {
			value = fmt.Sprintf("%g", v)
		}
		u.text(end, y, 88, compactRow, 3, mint, value, true)
	} else if l.fields {
		end = thresholdLeft
		tint, arrow := uintptr(dim), "⌄"
		if r.Enabled {
			tint = mint
		}
		if u.expanded == r {
			arrow = "⌃"
		}
		u.text(end, y, 70, compactRow, 2, tint, threshold(r, u.search.Item.Language.Text("Range", "Порог")), true)
		u.text(end+70, y, 16, compactRow, symbolFont, tint, arrow, true)
	}
	end = u.drawBadges(*l, end)
	first, tail := u.splitLabel(r.Label, end-labelLeft)
	if tail == "" {
		l.tooltip = u.modifierText(y+1, end, first, fg)
	} else {
		firstClipped := u.modifierText(y-7, end, first, fg)
		tailClipped := u.modifierText(y+9, end, tail, fg)
		l.tooltip = firstClipped || tailClipped
	}
	// Mods can add the original roll ranges or an affix name.
	if u.showMods && r.SourceText != "" && (r.SourceText != r.Label || r.Source != "" && !r.Variant) {
		l.tooltip = true
	}
	if u.expanded == r {
		u.fill(margin-4, y+compactRow, width-2*margin+8, rowHeight-compactRow, panel)
		for i, val := range []string{r.Min, r.Max} {
			x := []int{fieldMin, fieldMax}[i]
			label := u.search.Item.Language.Text([]string{"Min", "Max"}[i], []string{"Мин.", "Макс."}[i])
			u.text(x, y+compactRow+3, fieldWidth, 21, 2, dim, label, false)
			u.rounded(x, y+fieldY, fieldWidth, 28, lineColor)
			u.rounded(x+1, y+fieldY+1, fieldWidth-2, 26, dark)
			if val == "" {
				val = "—"
			}
			u.text(x+1, y+fieldY, fieldWidth-2, 28, 3, white, val, true)
		}
		if l.slider {
			u.drawSlider(r, y+sliderY)
		}
	}
	u.fill(margin-4, y+l.height-1, width-2*margin+8, 1, lineColor)
}

func (u *overlay) splitLabel(label string, available int) (string, string) {
	if u.textWidth(5, label) <= available-6 {
		return label, ""
	}
	var spaces []int
	for pos, r := range label {
		if r == ' ' {
			spaces = append(spaces, pos)
		}
	}
	i := sort.Search(len(spaces), func(i int) bool { return u.textWidth(5, label[:spaces[i]]) > available-6 })
	if i == 0 {
		return label, ""
	}
	pos := spaces[i-1]
	return label[:pos], strings.TrimSpace(label[pos+1:])
}

// Expand clipped labels in place. In Mods mode expose the original clipboard rolls.
func (u *overlay) drawFullLabel(l filterLine) {
	r := &u.search.Rows[l.index]
	end := width - margin
	if l.fields {
		end = thresholdLeft - 6
	}
	box := u.area(labelLeft, l.top+5, end-labelLeft, 20)
	selectObject.Call(u.dc, u.fonts[5])
	source := u.showMods && r.SourceText != ""
	label := r.Label
	if source {
		label = r.SourceText
		if r.Source != "" && !r.Variant {
			src := strings.TrimPrefix(r.Source, "explicit / ")
			if u.search.Item.Language == item.Russian {
				src = ruSource.Replace(src)
			}
			label = src + "\n" + label
		}
	}
	s := wide(label)
	const wrap = 0x810 // DT_NOPREFIX | DT_WORDBREAK
	drawText.Call(u.dc, uintptr(unsafe.Pointer(s)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), wrap|0x400)
	h := min(88, int(box.Bottom-box.Top)*96/u.dpi+6)
	top := l.top + 30 - h
	u.fill(labelLeft-3, top, end-labelLeft+3, h, 0x46546b)
	box = u.area(labelLeft, top+3, end-labelLeft, h-3)
	textColor.Call(u.dc, color(white))
	drawText.Call(u.dc, uintptr(unsafe.Pointer(s)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), wrap|0x8000)
}

func (u *overlay) drawSlider(r *trade.Row, y int) {
	s := scaleFor(*r)
	if u.drag.row == r {
		s = u.drag.scale
	}
	lo, hi := s.position(r.Min, sliderLeft), s.position(r.Max, sliderRight)
	u.fill(sliderLeft, y-2, sliderRight-sliderLeft, 4, lineColor)
	if lo < hi {
		u.fill(lo, y-2, hi-lo, 4, mint)
	}
	for _, x := range []int{lo, hi} {
		u.rounded(x-7, y-7, 14, 14, dark)
		u.rounded(x-5, y-5, 10, 10, mint)
	}
	u.fill(s.pixel(s.origin)-1, y-9, 2, 18, gold)
	u.text(sliderCenter-58, y-36, 116, 22, 6, gold, fmt.Sprintf(u.search.Item.Language.Text("Roll %g", "Ролл %g"), s.origin), true)
	for i, v := range []float64{s.low, s.high} {
		u.text([]int{sliderLeft - 30, sliderRight - 30}[i], y-36, 60, 22, 2, dim, fmt.Sprintf("%.5g", v), true)
	}
}
