package desktop

import (
	"fmt"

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
	waystoneHeader = -1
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
	sourceBox               rect
	slider, fields, tooltip bool
}

func (l *filterLine) checkboxAt(x, y int) bool {
	return x >= margin-4 && x < labelLeft && y >= l.top+12 && y < l.top+40
}

func (u *overlay) updateFilterCount() {
	active, total := 0, 0
	for i := range u.search.Rows {
		r := &u.search.Rows[i]
		if r.Available() {
			total++
			if r.Enabled {
				active++
			}
		}
	}
	u.filterCount = ""
	if total > 0 {
		u.filterCount = fmt.Sprintf("%d / %d", active, total)
	}
}

func (u *overlay) arrangeFilters() {
	u.updateFilterCount()
	u.lines = u.lines[:0]
	u.hoverColumn, u.hoverSource = nil, nil
	u.hoverSlider = nil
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
		} else if u.search.Rows[i].Available() {
			hasPrimary = true
		}
	}
	u.extra = u.extra && hasPrimary
	// Section headers occupy a scroll step but never become search filters.
	appendLine := func(line filterLine) bool {
		if skip > 0 {
			skip--
			return true
		}
		if y+line.height > limit && len(u.lines) > 0 {
			u.more = true
			return false
		}
		line.top = y
		u.lines = append(u.lines, line)
		y += line.height
		return true
	}
	groupStarted := false
	for i := range u.search.Rows {
		r := &u.search.Rows[i]
		if r.Kind == "waystone" {
			if !groupStarted {
				groupStarted = true
				if !appendLine(filterLine{index: waystoneHeader, height: 34}) {
					break
				}
			}
			if !u.showWaystone {
				continue
			}
		}
		if u.extra && r.Secondary() && !u.showHidden && !r.Enabled && r != u.column {
			continue
		}
		line := filterLine{index: i, height: rowHeight, tag: sourceBadge(u.search.Item, r), tier: tierBadge(u.search.Item, r)}
		line.fields = r.Numeric() && !r.Fixed
		line.slider = line.fields && (r.Range == nil || r.Range[0] < r.Range[1] || r.AllowZeroMin)
		if !appendLine(line) {
			break
		}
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

// Use the same bounds for clicks, hover feedback and the mouse wheel.
func (l *filterLine) inputAt(x, y int) boundSide {
	if !l.fields || y < l.top+fieldY || y >= l.top+fieldY+fieldHeight {
		return noBound
	}
	switch {
	case x >= fieldMin && x < fieldMin+fieldWidth:
		return lowerBound
	case x >= fieldMax && x < fieldMax+fieldWidth:
		return upperBound
	}
	return noBound
}

func (a *application) clickFilter(x, y int, rightClick bool) {
	u := &a.ui
	l := u.lineAt(y)
	if l == nil || x < margin-4 {
		return
	}
	if l.index == waystoneHeader {
		if !rightClick && x < width-margin {
			u.showWaystone = !u.showWaystone
			u.arrangeFilters()
			a.prices.scroll = min(a.prices.scroll, max(0, len(a.prices.hits)-a.listingRows()))
		}
		return
	}
	r := &u.search.Rows[l.index]
	if !r.Available() {
		return
	}
	if containsPoint(l.sourceBox, point{int32(x), int32(y)}) {
		if rightClick {
			a.finishEdit(true)
		}
		r.ToggleSource()
		a.clearOffers()
		u.updateFilterCount()
		u.hovered = -1
		u.status = idleStatus
		a.redraw()
		return
	}
	if rightClick && l.checkboxAt(x, y) {
		a.toggleColumn(r)
		return
	}
	onSlider := l.sliderAt(x, y)
	if !onSlider && x >= width-margin {
		return
	}
	input := l.inputAt(x, y) != noBound
	if rightClick && !input {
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
	defer u.updateFilterCount()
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
		if next := p.rowAt(u.logical(x), u.logical(y)); next != p.hovered {
			p.hovered = next
			a.redraw()
		}
		return
	}
	if !u.visible || len(u.lines) == 0 || u.drag.row != nil {
		return
	}
	x, y = u.logical(x), u.logical(y)
	next := -1
	var checkbox, slider, source *trade.Row
	handle := noBound
	if l := u.lineAt(y); l != nil && l.index != waystoneHeader {
		if containsPoint(l.sourceBox, point{int32(x), int32(y)}) {
			source = &u.search.Rows[l.index]
		} else if handle = l.inputAt(x, y); handle != noBound {
			slider = &u.search.Rows[l.index]
		} else if l.sliderAt(x, y) && u.search.Rows[l.index].Available() {
			slider = &u.search.Rows[l.index]
			handle = newDrag(slider, x, l.top).handle
		} else if l.checkboxAt(x, y) && u.search.Rows[l.index].Numeric() {
			checkbox = &u.search.Rows[l.index]
		} else if l.tooltip && x >= labelLeft && x < width && (x < thresholdLeft || !l.fields) {
			next = l.index
		}
	}
	if next != u.hovered || checkbox != u.hoverColumn || source != u.hoverSource || slider != u.hoverSlider || handle != u.hoverHandle {
		u.hoverSource = source
		u.hoverSlider, u.hoverHandle = slider, handle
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
