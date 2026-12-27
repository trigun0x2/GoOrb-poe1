package desktop

import (
	"math"
	"strconv"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/trade"
)

const (
	sliderRight  = fieldMax + fieldWidth - 6
	sliderLeft   = fieldMin + 6
	sliderCenter = (sliderLeft + sliderRight) / 2
	sliderRadius = (sliderRight - sliderLeft) / 2
	tierStart    = sliderLeft + (sliderRight-sliderLeft)/3
	sliderY      = 39
	snapDistance = 4
	grabRadius   = 6
)

type boundSide int

const (
	lowerBound boundSide = -1
	noBound    boundSide = 0
	upperBound boundSide = 1
)

func (l *filterLine) sliderAt(x, y int) bool {
	return l.slider && y >= l.top+fieldY+fieldHeight && y < l.top+l.height-1 &&
		x >= sliderLeft-grabRadius && x <= sliderRight+grabRadius
}

// Keep the scale fixed during a drag, including after a custom numeric edit.
type sliderScale struct {
	origin, low, high float64
	tierLow           float64
	decimal           bool
}

// WM_MOUSEWHEEL carries screen coordinates, even when sent to the child EDIT.
func (a *application) mouseWheel(w, l uintptr) {
	u := &a.ui
	delta := int(int16(w >> 16))
	if !u.visible || u.altHidden || u.drag.row != nil {
		return
	}
	if u.menu != noMenu {
		if u.menu == leagueMenu && delta != 0 {
			step := 1
			if delta > 0 {
				step = -1
			}
			u.menuOffset = max(0, min(u.menuOffset+step, len(u.menuLeagues)-u.visibleOptions(leagueMenu)))
			a.redraw()
		}
		return
	}
	if a.parent != nil || u.stash != nil || u.exchange != "" {
		a.scroll(delta)
		return
	}
	x := u.logical(int(int16(l)) - int(u.box.Left))
	y := u.logical(int(int16(l>>16)) - int(u.box.Top))
	if line := u.lineAt(y); line != nil {
		if side := line.inputAt(x, y); side != noBound {
			a.wheelBound(&u.search.Rows[line.index], side == upperBound, delta)
			return
		}
	}
	u.wheelField = nil
	a.scroll(delta)
}

func (a *application) wheelBound(r *trade.Row, upper bool, delta int) {
	u := &a.ui
	field, peer := &r.Min, &r.Max
	if upper {
		field, peer = &r.Max, &r.Min
	}
	steps := u.wheelSteps(field, delta)
	if steps == 0 {
		return
	}
	if u.edit != 0 && u.field != field {
		u.finishEdit(true)
	}
	exact := u.search.Bounds == trade.BoundExact
	if u.edit != 0 {
		// Keep keyboard edits in the native control so Esc still restores the original.
		value := u.steppedBound(r, u.boundText(), upper, steps)
		sendMessage.Call(u.edit, 0xc, 0, uintptr(unsafe.Pointer(wide(value))))
		if exact {
			u.exactPeer = peer
		}
		sendMessage.Call(u.edit, 0xb1, 0, ^uintptr(0))
		return
	}
	next := u.steppedBound(r, *field, upper, steps)
	if *field != next || !r.Enabled || exact && *peer != next {
		if exact {
			*peer = next
		}
		*field, r.Enabled = next, true
		u.status = idleStatus
		u.updateFilterCount()
		a.clearOffers()
		a.redraw()
	}
}

func (u *overlay) wheelSteps(field *string, delta int) int {
	if field != u.wheelField {
		u.wheelField, u.wheelDelta = field, 0
	}
	u.wheelDelta += delta
	steps := u.wheelDelta / 120
	u.wheelDelta %= 120
	return steps
}

func (u *overlay) steppedBound(r *trade.Row, raw string, upper bool, steps int) string {
	v := bound(raw, bound(r.Default(upper), r.Original()))
	units := 100
	if r.Decimal {
		units = 1
	}
	v = (math.Round(v*100) + float64(steps*units)) / 100
	if r.AllowZeroMin {
		v = max(0, v)
	}
	if lo, hi, ok := r.Limits(); ok && (u.search.Item.Rarity == "Unique" || r.ColumnKey() == "links") {
		v = max(lo, min(hi, v))
	}
	if u.search.Bounds != trade.BoundExact {
		if upper {
			v = max(v, bound(r.Min, v))
		} else {
			v = min(v, bound(r.Max, v))
		}
	}
	v = min(1e9, max(-1e9, v))
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func bound(text string, fallback float64) float64 {
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || math.Abs(v) > 1e9 {
		return fallback
	}
	return v
}

func scaleFor(r trade.Row) sliderScale {
	v := r.Original()
	if low, high, ok := r.Limits(); ok {
		s := sliderScale{origin: v, low: low, high: high, decimal: r.Decimal}
		if r.AllowZeroMin {
			s.low = min(0, low)
			// Reserve at least two thirds of the track for fine adjustments
			// inside the tier. The left segment still reaches zero.
			if low > high/3 && low < high {
				s.tierLow = low
			}
		}
		if s.low < s.high {
			return s
		}
	}
	radius := max(1, math.Abs(v)/2)
	if r.AllowZeroMin && v > 0 {
		// Without tier data keep the roll centred even after selecting zero.
		radius = v
	}
	radius = max(radius, math.Abs(bound(r.Min, v)-v), math.Abs(bound(r.Max, v)-v))
	low := v - radius
	if r.AllowZeroMin && v == 0 {
		low = 0
	}
	return sliderScale{origin: v, low: low, high: v + radius, decimal: r.Decimal}
}

func (s sliderScale) atOrigin(text string) bool {
	return text != "" && bound(text, math.NaN()) == s.origin
}

func (s sliderScale) position(text string, fallback int) int {
	if text == "" {
		return fallback
	}
	return s.pixel(bound(text, s.origin))
}
func (s sliderScale) pixel(v float64) int {
	left, right, low, high := s.segment(v < s.tierLow)
	x := left + int(math.Round((v-low)/(high-low)*float64(right-left)))
	return max(sliderLeft, min(sliderRight, x))
}

func (s sliderScale) segment(belowTier bool) (left, right int, low, high float64) {
	if s.tierLow == 0 {
		return sliderLeft, sliderRight, s.low, s.high
	}
	if belowTier {
		return sliderLeft, tierStart, s.low, s.tierLow
	}
	return tierStart, sliderRight, s.tierLow, s.high
}

func (s sliderScale) value(x int, upper bool) float64 {
	x = max(sliderLeft, min(x, sliderRight))
	dx := x - s.pixel(s.origin)
	// A roll close to either end must not make the endpoint unreachable.
	if x != sliderLeft && x != sliderRight && dx >= -snapDistance && dx <= snapDistance {
		return s.origin
	}
	left, right, low, high := s.segment(x < tierStart)
	v := low + float64(x-left)*(high-low)/float64(right-left)
	return max(s.low, min(s.high, trade.RoundBound(v, 0, s.decimal, upper)))
}

type sliderDrag struct {
	row        *trade.Row
	scale      sliderScale
	top, start int
	handle     boundSide
	grabOffset int
	moved      bool
}

func newDrag(r *trade.Row, x, top int) sliderDrag {
	s := scaleFor(*r)
	d := sliderDrag{row: r, scale: s, top: top, start: x}
	lo, hi := s.position(r.Min, sliderLeft), s.position(r.Max, sliderRight)
	// With coincident handles, wait for the user to choose a direction.
	if r.Min != "" && r.Max != "" && lo == hi && x >= lo-grabRadius && x <= hi+grabRadius {
		d.grabOffset = lo - x
		return d
	}
	if (r.Min == "") != (r.Max == "") {
		d.handle = upperBound
		if r.Max == "" {
			d.handle = lowerBound
		}
	} else if x*2 <= lo+hi {
		d.handle = lowerBound
	} else {
		d.handle = upperBound
	}
	thumb := lo
	if d.handle == upperBound {
		thumb = hi
	}
	if x > thumb-grabRadius && x < thumb+grabRadius {
		d.grabOffset = thumb - x
	} else {
		d.moved = true // A click on the track moves the nearest handle immediately.
	}
	return d
}

func (d *sliderDrag) move(x int) bool {
	if !d.moved && x == d.start {
		return false
	}
	d.moved = true
	if d.handle == noBound {
		if x < d.start {
			d.handle = lowerBound
		} else {
			d.handle = upperBound
		}
	}
	r := d.row
	if x > sliderLeft && x < sliderRight {
		x += d.grabOffset
	}
	v := d.scale.value(x, d.handle == upperBound)
	field := &r.Min
	if d.handle == lowerBound {
		v = min(v, bound(r.Max, v))
	} else {
		field = &r.Max
		v = max(v, bound(r.Min, v))
	}
	next := strconv.FormatFloat(v, 'f', -1, 64)
	if *field == next {
		return false
	}
	*field = next
	return true
}

func (a *application) moveDrag(pixelX int) {
	u := &a.ui
	if u.drag.move(u.logical(pixelX)) {
		dirty := u.area(0, u.drag.top, width, rowHeight)
		inset := int32(u.mainInset())
		dirty.Left += inset
		dirty.Right += inset
		invalidate.Call(a.hwnd, uintptr(unsafe.Pointer(&dirty)), 0)
	}
}

func (u *overlay) cancelDrag() {
	if u.drag.row == nil {
		return
	}
	u.drag = sliderDrag{}
	u.hoverSlider = nil
	releaseMouse.Call()
}

func (a *application) endDrag() {
	if a.ui.drag.row == nil {
		return
	}
	a.ui.cancelDrag()
	a.redraw()
}
