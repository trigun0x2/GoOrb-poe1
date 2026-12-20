package main

import (
	"math"
	"strconv"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/trade"
)

const (
	sliderRight  = fieldMax - 24
	sliderLeft   = fieldMin + fieldWidth + 24
	sliderCenter = (sliderLeft + sliderRight) / 2
	sliderRadius = (sliderRight - sliderLeft) / 2
	sliderY      = fieldY + 14
	snapDistance = 7
)

// Keep the scale fixed during a drag, including after a custom numeric edit.
type sliderScale struct {
	origin, low, high float64
	decimal           bool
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
	decimal := r.Decimal || v != math.Trunc(v)
	if b := r.Range; b != nil {
		low := b[0]
		if r.AllowZeroMin {
			low = min(0, low)
		}
		if low < b[1] {
			return sliderScale{v, low, b[1], decimal}
		}
	}
	radius := max(1, math.Abs(v)/2)
	if r.AllowZeroMin {
		// Without tier data keep the roll centred even after selecting zero.
		radius = v
	}
	radius = max(radius, math.Abs(bound(r.Min, v)-v), math.Abs(bound(r.Max, v)-v))
	return sliderScale{v, v - radius, v + radius, decimal}
}

func (s sliderScale) position(text string, fallback int) int {
	if text == "" {
		return fallback
	}
	return s.pixel(bound(text, s.origin))
}
func (s sliderScale) pixel(v float64) int {
	x := sliderLeft + int(math.Round((v-s.low)/(s.high-s.low)*(sliderRight-sliderLeft)))
	return max(sliderLeft, min(sliderRight, x))
}

func (s sliderScale) value(x int) float64 {
	x = max(sliderLeft, min(x, sliderRight))
	dx := x - s.pixel(s.origin)
	// A roll close to either end must not make the endpoint unreachable.
	if x != sliderLeft && x != sliderRight && dx >= -snapDistance && dx <= snapDistance {
		return s.origin
	}
	v := s.low + float64(x-sliderLeft)*(s.high-s.low)/(sliderRight-sliderLeft)
	if !s.decimal {
		return math.Round(v)
	}
	return math.Round(v*100) / 100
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
	if r.Max == "" && x >= sliderRight-5 && lo < sliderRight-10 {
		d.handle = 1
	} else if r.Min == "" && x <= sliderLeft+5 && hi > sliderLeft+10 {
		d.handle = -1
	} else if (r.Min == "") != (r.Max == "") {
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
	v := d.scale.value(x)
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
