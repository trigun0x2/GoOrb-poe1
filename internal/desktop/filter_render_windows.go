package desktop

import (
	"fmt"
	"sort"
	"strings"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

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
		u.rounded(margin, rarityTop, width-2*margin, modeHeight, panel)
		for _, option := range rarityOptions {
			fg := option.color
			w := option.right - option.left
			if option.value == s.Rarity {
				u.fill(option.left+5, rarityTop+modeHeight-2, w-10, 2, fg)
			}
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
	u.text(margin, 36, width-2*margin, 28, 1, gold, title, false)
	baseWidth := width - 2*margin
	if it.Corrupted {
		baseWidth -= 100
		u.text(margin+baseWidth, 60, 100, 21, 6, red, lang.Text("Corrupted", "Осквернено"), true)
	}
	u.text(margin, 60, baseWidth, 21, 2, dim, base, false)
	a.drawEstimate()
	u.drawScope()
	u.fill(1, modeTop-10, width-2, 1, lineColor)
	if u.compared != nil {
		u.text(margin, modeTop, modeLeft-margin-6, modeHeight, 3, mint, "×  "+lang.Text("Comparing · ", "Сравнение · ")+u.compared.Seller, false)
	} else if u.hoverSource != nil {
		u.text(margin, modeTop, modeLeft-margin-6, modeHeight, 5, mint, lang.Text("Click · Change source", "Клик · Сменить тип"), false)
	} else if u.hoverColumn != nil {
		hint := lang.Text("Right-click · Show roll", "ПКМ · Показать ролл")
		if u.hoverColumn == u.column {
			hint = lang.Text("Right-click · Hide roll", "ПКМ · Скрыть ролл")
		}
		u.text(margin, modeTop, modeLeft-margin-6, modeHeight, 5, columnYellow, hint, false)
	} else {
		title := lang.Text("Properties", "Свойства")
		u.text(margin, modeTop, 110, modeHeight, 3, white, title, false)
		if u.filterCount != "" {
			u.text(margin+u.textWidth(3, title)+10, modeTop, 76, modeHeight, 6, mint, u.filterCount, false)
		}
	}
	preset := lang.Text("Auto", "Авто")
	if percent := u.search.Tolerance(); percent > 0 {
		preset = fmt.Sprintf("±%d%%", percent)
	}
	for i, label := range []string{lang.Text("Min", "Мин"), preset, lang.Text("Max", "Макс"), lang.Text("Exact", "Точно")} {
		x := modeLeft + i*modeWidth
		bg, fg := uintptr(panel), uintptr(dim)
		if trade.BoundMode(i) == u.search.Bounds {
			bg, fg = mint, dark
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
	arrow := chevronUp
	if u.collapsed {
		arrow = chevronDown
	}
	u.text(margin+113, y, 20, 27, navigationFont, dim, arrow, true)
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
		c, bg, pos = white, toggleOn, x+11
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

func (u *overlay) drawWaystoneHeader(y int) {
	active, total := 0, 0
	for i := range u.search.Rows {
		r := &u.search.Rows[i]
		if r.Kind == "waystone" && r.Available() {
			total++
			if r.Enabled {
				active++
			}
		}
	}
	arrow, tint := chevronDown, uintptr(dim)
	if u.showWaystone {
		arrow = chevronUp
	}
	if active > 0 {
		tint = mint
	}
	u.rounded(margin, y+2, width-2*margin, 28, panel)
	u.text(margin+12, y+2, 300, 28, 3, white, u.search.Item.Language.Text("Waystone properties", "Свойства путевого камня"), false)
	u.text(width-margin-90, y+2, 54, 28, 5, tint, fmt.Sprintf("%d / %d", active, total), true)
	u.text(width-margin-32, y+2, 24, 28, navigationFont, tint, arrow, true)
}

func (u *overlay) drawRow(l *filterLine) {
	if l.index == waystoneHeader {
		u.drawWaystoneHeader(l.top)
		return
	}
	r := &u.search.Rows[l.index]
	y := l.top
	bg, fg := uintptr(dark), uintptr(dim)
	if r.Enabled {
		bg, fg = selected, white
	}
	u.fill(margin-4, y, width-2*margin+8, rowHeight, bg)
	if r.Enabled {
		u.fill(margin-4, y+1, 2, rowHeight-3, mint)
	}
	x := margin + 5
	if r == u.column {
		u.rounded(x-4, y+14, 23, 23, columnYellow)
		u.rounded(x-2, y+16, 19, 19, bg)
	}
	switch {
	case !r.Available():
		fg = dim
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
	l.sourceBox = rect{}
	if value != "" {
		end -= 62
		u.rounded(end, y+15, 58, 21, lineColor)
		u.text(end, y+15, 58, 21, 3, mint, value, true)
	} else {
		end = u.drawBadges(l, end)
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
	if r.Local() || u.showMods && r.SourceText != "" && (r.SourceText != r.Label || r.Source != "" && !r.Variant) {
		l.tooltip = true
	}
	u.fill(margin-4, y+l.height-1, width-2*margin+8, 1, dark)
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
	source := (r.Local() || u.showMods) && r.SourceText != ""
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
	u.fill(labelLeft-3, top, end-labelLeft+3, h, tooltipBackground)
	box = u.area(labelLeft, top+3, end-labelLeft, h-3)
	textColor.Call(u.dc, color(white))
	drawText.Call(u.dc, uintptr(unsafe.Pointer(s)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), wrap|0x8000)
}

func (u *overlay) drawBounds(l *filterLine, r *trade.Row) {
	tr := u.search.Item.Language.Text
	hot, handle := u.hoverSlider == r, u.hoverHandle
	if u.drag.row != nil {
		hot, handle = u.drag.row == r, u.drag.handle
	}
	focused := func(side boundSide) bool { return hot && (handle == noBound || handle == side) }
	tint := uintptr(dim)
	if r.Enabled {
		tint = white
	}
	sides := [...]boundSide{lowerBound, upperBound}
	loText, hiText := r.Min, r.Max
	if u.edit != 0 && (u.field == &r.Min || u.field == &r.Max) {
		draft := u.boundText()
		if u.field == &r.Min || u.exactPeer == &r.Min {
			loText = draft
		}
		if u.field == &r.Max || u.exactPeer == &r.Max {
			hiText = draft
		}
	}
	for i, val := range []string{loText, hiText} {
		x, y := []int{fieldMin, fieldMax}[i], l.top+fieldY
		fg, bg := tint, uintptr(panel)
		if focused(sides[i]) {
			fg, bg = mint, boundFocus
			u.rounded(x-1, y-1, fieldWidth+2, fieldHeight+2, mint)
		}
		u.rounded(x, y, fieldWidth, fieldHeight, bg)
		if val == "" {
			label := []string{tr("Min", "Мин."), tr("Max", "Макс.")}[i]
			u.text(x, y, fieldWidth, fieldHeight, 6, dim, label, true)
		} else {
			u.text(x, y, fieldWidth, fieldHeight, 3, fg, val, true)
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
	const left, right = fieldMin, fieldMax + fieldWidth
	u.roundedBox(left, y-6, right-left, 12, 4, sliderBackground)
	lo, hi := s.position(loText, left+2), s.position(hiText, right-2)
	if lo <= hi && (loText != "" || hiText != "") {
		from, to := uintptr(sliderMutedStart), uintptr(sliderMutedEnd)
		if r.Enabled || hot {
			from, to = sliderActiveStart, sliderActiveEnd
		}
		if hi-lo < 4 {
			// Exact and very narrow intervals still need a visible selection.
			u.fill((lo+hi)/2-2, y-5, 4, 10, to)
		} else {
			if loText == "" {
				from, to = to, from
			}
			u.gradient(lo, y-5, hi-lo, 10, from, to)
		}
	}
	if s.tierLow != 0 {
		u.fill(tierStart, y-3, 1, 6, sliderTick)
	}
	for i, x := range []int{lo, hi} {
		if focused(sides[i]) {
			u.fill(x-1, y-5, 2, 10, white)
		}
	}
	// Mark the original roll without covering the selected interval.
	origin, mark := s.pixel(s.origin), uintptr(dim)
	if s.atOrigin(loText) || s.atOrigin(hiText) {
		mark = gold
	}
	u.fill(origin-1, y-7, 2, 4, mark)
	u.fill(origin-1, y+3, 2, 4, mark)
}
