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
)

// Keep the scale fixed during a drag, including after a custom numeric edit.
type sliderScale struct {
	origin, low, high float64
	tierLow           float64
	decimal           bool
}

// Keep wheel edits in the native control until commit, so Esc still restores
// the original bound. Apply wheel steps in whole units or hundredths.
func (u *overlay) stepBound(delta int) bool {
	if u.edit == 0 || u.exchange != "" || u.field == nil {
		return false
	}
	for i := range u.search.Rows {
		r := &u.search.Rows[i]
		if u.field != &r.Min && u.field != &r.Max {
			continue
		}
		u.wheelDelta += delta
		steps := u.wheelDelta / 120
		u.wheelDelta %= 120
		if steps == 0 {
			return true
		}
		raw := u.boundText()
		v := bound(raw, bound(r.Default(u.field == &r.Max), r.Original()))
		units := 100
		if r.Decimal {
			units = 1
		}
		v = (math.Round(v*100) + float64(steps*units)) / 100
		if r.AllowZeroMin {
			v = max(0, v)
		}
		if lo, hi, ok := r.Limits(); ok && u.search.Item.Rarity == "Unique" {
			v = max(lo, min(hi, v))
		}
		v = min(1e9, max(-1e9, v))
		value := strconv.FormatFloat(v, 'f', -1, 64)
		sendMessage.Call(u.edit, 0xc, 0, uintptr(unsafe.Pointer(wide(value))))
		sendMessage.Call(u.edit, 0xb1, 0, ^uintptr(0))
		return true
	}
	return false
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
	if r.AllowZeroMin {
		// Without tier data keep the roll centred even after selecting zero.
		radius = v
	}
	radius = max(radius, math.Abs(bound(r.Min, v)-v), math.Abs(bound(r.Max, v)-v))
	return sliderScale{origin: v, low: v - radius, high: v + radius, decimal: r.Decimal}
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
	row                *trade.Row
	scale              sliderScale
	top, start, handle int
	grabOffset         int
	moved              bool
}

func newDrag(r *trade.Row, x, top int) sliderDrag {
	s := scaleFor(*r)
	d := sliderDrag{row: r, scale: s, top: top, start: x}
	lo, hi := s.position(r.Min, sliderLeft), s.position(r.Max, sliderRight)
	// With coincident handles, wait for the user to choose a direction.
	if r.Min != "" && r.Max != "" && lo == hi && x >= lo-snapDistance && x <= hi+snapDistance {
		return d
	}
	if (r.Min == "") != (r.Max == "") {
		d.handle = 1
		if r.Max == "" {
			d.handle = -1
		}
	} else if x*2 <= lo+hi {
		d.handle = -1
	} else {
		d.handle = 1
	}
	thumb := lo
	if d.handle == 1 {
		thumb = hi
	}
	if x >= thumb-5 && x <= thumb+5 {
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
	if d.handle == 0 {
		if x < d.start {
			d.handle = -1
		} else {
			d.handle = 1
		}
	}
	r := d.row
	if x > sliderLeft && x < sliderRight {
		x += d.grabOffset
	}
	v := d.scale.value(x, d.handle > 0)
	field := &r.Min
	if d.handle < 0 {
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
	if u.drag.move(pixelX * 96 / u.dpi) {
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
	releaseMouse.Call()
}

func (a *application) endDrag() {
	if a.ui.drag.row == nil {
		return
	}
	a.ui.cancelDrag()
	a.redraw()
}
