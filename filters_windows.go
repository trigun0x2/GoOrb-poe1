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
	taggedRow      = 52
	controlsHeight = 34
	collapseEnd    = margin + 160
	modsLeft       = width - margin - 100
	labelLeft      = margin + 20
)

// A filter's measured position is shared by drawing, hit testing and scrolling.
type filterLine struct {
	index, top, height int
	tag, tier          badge
	slider, fields     bool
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
		line.slider = line.fields && (r.Range != nil && r.Range[0] < r.Range[1] || r.Range == nil && u.showMods && u.search.Item.Rarity != "Unique")
		if line.slider {
			line.height = rowHeight
		} else if line.tag.label != "" || line.tier.label != "" {
			line.height = taggedRow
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
	input := l.fields && x >= fieldMin && dy >= 7 && dy < 31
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
		a.startEdit(field, left, l.top+5, r.Default(x >= fieldMax))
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
	if l := u.lineAt(y); l != nil && x >= labelLeft && (x < fieldMin || !l.fields) && (y-l.top < 31 || !l.slider || x < sliderLeft) {
		next = l.index
	}
	if next != u.hovered {
		u.hovered = next
		a.redraw()
	}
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
	state, tint := lang.Text("Not corrupted", "Не осквернено"), uintptr(dim)
	if it.Corrupted {
		state, tint = lang.Text("Corrupted", "Осквернено"), red
	}
	u.rounded(margin, 41, width-2*margin, 23, panel)
	u.text(margin+7, 41, 278, 23, 7, white, title, false)
	u.text(width-margin-116, 41, 116, 23, 6, tint, state, true)
	u.text(margin+7, 65, 299, 23, 5, dim, base, false)
	if it.Level > 0 {
		u.text(width-margin-85, 65, 85, 23, 6, dim, fmt.Sprintf(lang.Text("iLvl  %d", "Ур.  %d"), it.Level), true)
	}
	for i, label := range []string{"±10%", lang.Text("Exact", "Точно")} {
		x := margin + i*modeWidth
		fg := uintptr(dim)
		u.rounded(x, modeTop, modeWidth-3, modeHeight, panel)
		if (i == 1) == u.search.Exact {
			fg = white
			u.rounded(x, modeTop, modeWidth-3, modeHeight, 0x9caec6)
			u.rounded(x+1, modeTop+1, modeWidth-5, modeHeight-2, panel)
		}
		style := 5
		if i == 0 {
			style = 0
		}
		u.text(x, modeTop, modeWidth-3, modeHeight, style, fg, label, true)
	}
	a.drawEstimate()
	for _, l := range u.lines {
		u.drawRow(l)
	}
	if len(u.search.Rows) == 0 {
		return
	}
	y := u.controlsTop()
	caption := lang.Text("Collapse", "Свернуть")
	if u.collapsed {
		caption = lang.Text("Expand", "Развернуть")
	}
	u.fill(margin, y, collapseEnd-margin, 27, 0x4a5568)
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

func (u *overlay) drawRow(l filterLine) {
	r := &u.search.Rows[l.index]
	y := l.top
	u.fill(margin, y+l.height-1, width-2*margin, 1, lineColor)
	c := uintptr(white)
	if !r.Available() {
		c = dim
		u.text(margin, y+7, 12, 24, 0, dim, "–", true)
	} else if r.Enabled {
		c = white
		u.fill(margin, y+13, 12, 12, white)
		u.text(margin-2, y+7, 16, 24, symbolFont, panel, "✓", true)
	} else {
		u.fill(margin, y+13, 12, 12, 0xa0aec0)
		u.fill(margin+2, y+15, 8, 8, dark)
	}
	labelEnd := width - margin
	if l.fields {
		labelEnd = fieldMin - 6
		for i, val := range []string{r.Min, r.Max} {
			x := fieldMin + i*(fieldWidth+1)
			u.rounded(x, y+8, fieldWidth, 22, panel)
			if i == 0 {
				u.fill(x+fieldWidth-4, y+8, 4, 22, panel)
			} else {
				u.fill(x, y+8, 4, 22, panel)
			}
			fg := uintptr(0xe2e8f0)
			style := 3
			if val == "" {
				val = u.search.Item.Language.Text([]string{"MIN", "MAX"}[i], []string{"МИН", "МАКС"}[i])
				fg, style = 0x8593a9, 6
			} else if len(val) > 5 {
				style = 6
			}
			u.text(x+1, y+8, fieldWidth-2, 22, style, fg, val, true)
		}
	}
	first, tail := r.Label, ""
	if l.height > compactRow {
		first, tail = u.splitLabel(r.Label, labelEnd-labelLeft)
	}
	u.modifierText(y, labelEnd, first, c)
	u.drawBadges(l, tail)
	if l.slider {
		u.drawSlider(r, y+sliderY)
	}
}

// Fill the first line up to the input fields, then continue on the left
// of the slider. Keep the row height and all pointer targets stable.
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
		end = fieldMin - 6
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
	if !source && box.Bottom-box.Top <= int32(u.px(21)) && box.Right <= int32(u.px(end)) {
		return
	}
	h := min(88, int(box.Bottom-box.Top)*96/u.dpi+6)
	top := l.top + 30 - h
	u.fill(labelLeft-3, top, end-labelLeft+3, h, 0x46546b)
	box = u.area(labelLeft, top+3, end-labelLeft, h-3)
	textColor.Call(u.dc, color(white))
	drawText.Call(u.dc, uintptr(unsafe.Pointer(s)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), wrap|0x8000)
}

// The gradient points towards the open end. A two-sided range has a solid fill.
func (u *overlay) drawSlider(r *trade.Row, y int) {
	s := scaleFor(*r)
	if u.drag.row == r {
		s = u.drag.scale
	}
	lo, hi := s.position(r.Min, sliderLeft), s.position(r.Max, sliderRight)
	mark := s.pixel(s.origin)
	const track = 0x4a5568
	const bright = 0xcbd5e0
	u.rounded(sliderLeft, y-10, sliderRight-sliderLeft, 20, track)
	if lo < hi && (r.Min != "" || r.Max != "") {
		a, b := uintptr(bright), uintptr(bright)
		if r.Max == "" {
			a = 0x727f94
		}
		if r.Min == "" {
			b = 0x727f94
		}
		u.gradient(lo, y-8, hi-lo, 16, a, b)
	}
	u.fill(mark-1, y-9, 2, 4, panel)
	u.fill(mark-1, y+5, 2, 4, panel)
	for i, x := range []int{lo, hi} {
		if i == 0 && r.Min == "" || i == 1 && r.Max == "" {
			continue
		}
		fg := uintptr(white)
		if x == mark {
			fg = 0xffac78
		}
		if r.Range != nil && (x < sliderLeft+37 || x > sliderRight-37) {
			u.fill(x-1, y-9, 2, 4, fg)
			u.fill(x-1, y+5, 2, 4, fg)
		} else {
			u.fill(x-1, y-9, 2, 18, fg)
		}
	}
	if r.Range != nil {
		for i, v := range r.Range {
			label := fmt.Sprintf("%g", v)
			w := min(72, u.textWidth(5, label)+4)
			x := sliderLeft + 3
			if i == 1 {
				x = sliderRight - w - 3
			}
			fg := uintptr(0xa0aec0)
			if x+w/2 >= lo && x+w/2 <= hi && (r.Min != "" || r.Max != "") {
				fg = panel
			}
			u.text(x, y-9, w, 18, 5, fg, label, true)
		}
	}
}

func (u *overlay) gradient(x, y, w, h int, left, right uintptr) {
	type vertex struct {
		x, y                    int32
		red, green, blue, alpha uint16
	}
	makeVertex := func(x, y int, c uintptr) vertex {
		return vertex{int32(u.px(x)), int32(u.px(y)), uint16(c>>16) << 8, uint16(c>>8) << 8, uint16(c) << 8, 0}
	}
	vertices := [2]vertex{makeVertex(x, y, left), makeVertex(x+w, y+h, right)}
	indices := [2]uint32{0, 1}
	gradientFill.Call(u.dc, uintptr(unsafe.Pointer(&vertices)), 2, uintptr(unsafe.Pointer(&indices)), 1, 0)
}
