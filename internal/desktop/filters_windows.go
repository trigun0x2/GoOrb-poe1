package desktop

import (
	"fmt"
	"sort"
	"strings"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const (
	thresholdLeft  = fieldMin - 6
	controlsHeight = 34
	collapseEnd    = margin + 160
	modsLeft       = width - margin - 100
	labelLeft      = margin + 28
	rarityTop      = modeTop - 43
	scopeTop       = rarityTop - 32
	levelLeft      = margin + 116
	corruptionLeft = levelLeft + 156
)

// Shared hit boxes leave wider segments for the longer Russian labels.
var rarityOptions = [...]struct {
	value       trade.Rarity
	left, right int
	en, ru      string
	color       uintptr
}{
	{trade.AnyRarity, margin, 66, "Any", "Любая", mint},
	{trade.NonUnique, 70, 148, "Non-unique", "Не уник.", mint},
	{trade.Normal, 152, 218, "Normal", "Обычная", white},
	{trade.Magic, 222, 304, "Magic", "Магическая", 0x9caaff},
	{trade.Rare, 308, 364, "Rare", "Редкая", 0xffe475},
	{trade.Unique, 368, width - margin, "Unique", "Уникальная", 0xf3a063},
}

// A filter's measured position is shared by drawing, hit testing and scrolling.
type filterLine struct {
	index, top, height      int
	tag, tier               badge
	slider, fields, tooltip bool
}

func (l *filterLine) checkboxAt(x, y int) bool {
	return x >= margin-4 && x < labelLeft && y >= l.top+12 && y < l.top+40
}

func (u *overlay) arrangeFilters() {
	u.lines = u.lines[:0]
	u.hoverColumn = nil
	u.hovered, u.extra, u.more = -1, false, false
	if u.collapsed || u.exchange != "" || len(u.search.Rows) == 0 {
		return
	}
	limit := u.height() - footer - u.limitBar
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
		if u.extra && r.Secondary() && !u.showHidden && !r.Enabled && r != u.column {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		line := filterLine{index: i, top: y, height: rowHeight, tag: sourceBadge(u.search.Item, r), tier: tierBadge(u.search.Item, r)}
		line.fields = r.Numeric() && !r.Fixed
		line.slider = line.fields && (r.Range == nil || r.Range[0] < r.Range[1] || r.AllowZeroMin)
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

func (a *application) clickFilter(x, y int, rightClick bool) {
	u := &a.ui
	l := u.lineAt(y)
	if l == nil || x < margin-4 {
		return
	}
	r := &u.search.Rows[l.index]
	dy := y - l.top
	if rightClick && l.checkboxAt(x, y) {
		a.toggleColumn(r)
		return
	}
	onSlider := l.slider && dy >= sliderY-10 && dy <= sliderY+10 && x >= sliderLeft-5 && x <= sliderRight+5
	if !onSlider && x >= width-margin {
		return
	}
	input := l.fields && dy >= fieldY && dy < fieldY+fieldHeight && (x >= fieldMin && x < fieldMin+fieldWidth || x >= fieldMax && x < fieldMax+fieldWidth)
	if rightClick && !input {
		return
	}
	if !r.Available() {
		u.status = u.search.Item.Language.Text("No reliable trade ID for this modifier", "Для свойства нет торгового фильтра")
		return
	}
	if rightClick {
		a.finishEdit(true)
		u.status = idleStatus
	}
	if l.fields && x >= thresholdLeft && !input && !onSlider {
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
		if rightClick {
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
	if p := u.stash; p != nil {
		if next := p.rowAt(x*96/u.dpi, y*96/u.dpi); next != p.hovered {
			p.hovered = next
			a.redraw()
		}
		return
	}
	if !u.visible || len(u.lines) == 0 || u.drag.row != nil {
		return
	}
	x, y = x*96/u.dpi, y*96/u.dpi
	next := -1
	var checkbox *trade.Row
	if l := u.lineAt(y); l != nil {
		if l.checkboxAt(x, y) && u.search.Rows[l.index].Numeric() {
			checkbox = &u.search.Rows[l.index]
		} else if l.tooltip && x >= labelLeft && x < width && (x < thresholdLeft || !l.fields) {
			next = l.index
		}
	}
	if next != u.hovered || checkbox != u.hoverColumn {
		u.hovered, u.hoverColumn = next, checkbox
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
	if s.UniqueName() != "" {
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
	if s.CanFilterRarity() {
		for _, option := range rarityOptions {
			bg, fg := uintptr(panel), option.color
			if option.value == s.Rarity {
				bg, fg = fg, dark
			}
			w := option.right - option.left
			u.rounded(option.left, rarityTop, w, modeHeight, bg)
			u.text(option.left, rarityTop, w, modeHeight, 6, fg, tr(option.en, option.ru), true)
		}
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
	} else if u.hoverColumn != nil {
		hint := lang.Text("Right-click · Show roll in listings", "ПКМ · Показать ролл в таблице")
		if u.hoverColumn == u.column {
			hint = lang.Text("Right-click · Hide roll", "ПКМ · Скрыть ролл")
		}
		u.text(margin, modeTop, 252, modeHeight, 5, columnYellow, hint, false)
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
	preset := lang.Text("Auto", "Авто")
	if percent := u.search.Tolerance(); percent > 0 {
		preset = fmt.Sprintf("±%d%%", percent)
	}
	for i, label := range []string{lang.Text("All", "Все"), preset, lang.Text("Exact", "Точно")} {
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
	u.fill(margin-4, y, width-2*margin+8, rowHeight, bg)
	x := margin + 5
	if r == u.column {
		u.rounded(x-4, y+14, 23, 23, columnYellow)
		u.rounded(x-2, y+16, 19, 19, bg)
	}
	switch {
	case !r.Available():
		fg = dim
		u.text(x, y, 15, rowHeight, 3, dim, "–", true)
	case r.Enabled:
		u.rounded(x, y+18, 15, 15, mint)
		u.text(x, y, 15, rowHeight, symbolFont, dark, "✓", true)
	default:
		u.rounded(x, y+18, 15, 15, dim)
		u.rounded(x+1, y+19, 13, 13, bg)
	}
	end := width - margin
	if l.fields {
		end = thresholdLeft
		u.drawBounds(l, r)
	}
	var value string
	if u.compared != nil {
		if v, ok := u.compared.Roll(*r); ok {
			value = r.RollText(v)
		}
	}
	if value != "" {
		end -= 62
		u.rounded(end, y+15, 58, 21, lineColor)
		u.text(end, y+15, 58, 21, 3, mint, value, true)
	} else {
		end = u.drawBadges(*l, end)
	}
	first, tail := u.splitLabel(r.Label, end-labelLeft)
	if tail == "" {
		l.tooltip = u.modifierText(y+7, end, first, fg)
	} else {
		firstClipped := u.modifierText(y-1, end, first, fg)
		tailClipped := u.modifierText(y+15, end, tail, fg)
		l.tooltip = firstClipped || tailClipped
	}
	// Mods can add the original roll ranges or an affix name.
	if u.showMods && r.SourceText != "" && (r.SourceText != r.Label || r.Source != "" && !r.Variant) {
		l.tooltip = true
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

func (u *overlay) drawBounds(l *filterLine, r *trade.Row) {
	tr := u.search.Item.Language.Text
	tint, track := uintptr(dim), uintptr(0x67788b)
	if r.Enabled {
		tint, track = white, mint
	}
	for i, val := range []string{r.Min, r.Max} {
		x, y := []int{fieldMin, fieldMax}[i], l.top+fieldY
		u.rounded(x, y, fieldWidth, fieldHeight, lineColor)
		u.rounded(x+1, y+1, fieldWidth-2, fieldHeight-2, panel)
		if val == "" {
			label := []string{tr("Min", "Мин."), tr("Max", "Макс.")}[i]
			u.text(x, y, fieldWidth, fieldHeight, 6, dim, label, true)
		} else {
			u.text(x, y, fieldWidth, fieldHeight, 3, tint, val, true)
		}
	}
	if !l.slider {
		return
	}
	y := l.top + sliderY
	s := scaleFor(*r)
	if u.drag.row == r {
		s = u.drag.scale
	}
	loText, hiText := r.Min, r.Max
	if u.edit != 0 {
		switch u.field {
		case &r.Min:
			loText = u.boundText()
		case &r.Max:
			hiText = u.boundText()
		}
	}
	lo, hi := s.position(loText, sliderLeft), s.position(hiText, sliderRight)
	u.fill(sliderLeft, y-1, sliderRight-sliderLeft, 3, lineColor)
	if lo < hi && (loText != "" || hiText != "") {
		u.fill(lo, y-1, hi-lo, 3, track)
	}
	if s.tierLow != 0 {
		u.fill(tierStart, y-4, 1, 9, dim)
	}
	u.fill(s.pixel(s.origin)-1, y-7, 2, 14, gold)
	if loText != "" || hiText == "" {
		u.rounded(lo-5, y-5, 10, 10, track)
	}
	if hiText != "" || loText == "" {
		u.rounded(hi-5, y-5, 10, 10, track)
	}
}
