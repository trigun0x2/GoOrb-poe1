package desktop

import (
	"net/url"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestSliderOriginMarker(t *testing.T) {
	s := sliderScale{low: 0, high: 67, origin: 67}
	if s.position("80", sliderLeft) != s.pixel(s.origin) || s.atOrigin("80") || !s.atOrigin("67.0") {
		t.Fatal("only the original value should highlight the marker, even at a clamped endpoint")
	}
	s.origin = 0
	if s.atOrigin("") || s.atOrigin("-") || !s.atOrigin("0") {
		t.Fatal("missing or partial input must not match a zero roll")
	}
}

func TestSliderHoverAndGrab(t *testing.T) {
	a := application{}
	u := &a.ui
	u.dpi, u.visible = 96, true
	u.search = trade.New(item.Item{Level: 82})
	r := &u.search.Rows[0]
	r.Min, r.Max = "82", "82"
	u.lines = []filterLine{{index: 0, top: header, height: rowHeight, slider: true, fields: true}}
	x := scaleFor(*r).pixel(82)
	for _, dx := range []int{-20, 0, 20} {
		a.hoverFilter(x+dx, header+sliderY)
		if u.hoverSlider != r || u.hoverHandle != newDrag(r, x+dx, header).handle {
			t.Fatal("highlight differs from drag target", dx)
		}
	}
	a.hoverFilter(fieldMin+10, header+fieldY+fieldHeight-1)
	if u.hoverSlider != r || u.hoverHandle != -1 {
		t.Fatal("minimum input should highlight the lower bound")
	}
}

func TestSlider(t *testing.T) {
	for _, tc := range []struct {
		name       string
		value      float64
		exact      bool
		grab, move int
		min, max   string
	}{
		{"lower snaps", 100, false, -6, -3, "100", "110"},
		{"upper snaps", 100, false, 6, 3, "90", "100"},
		{"upper outside magnet", 100, false, 6, 7, "90", "112"},
		{"lower outside magnet", 100, false, -6, -7, "88", "110"},
		{"lower cannot cross", 100, false, -24, 120, "110", "110"},
		{"upper cannot cross", 100, false, 24, -120, "90", "90"},
		{"exact left", 100, true, 0, -sliderRadius / 2, "50", "100"},
		{"exact right", 100, true, 0, sliderRadius / 2, "100", "150"},
		{"negative", -20, false, 24, 4, "-22", "-20"},
		{"decimal", 1.25, false, -15, -4, "1.25", "1.38"},
		{"fractional minimum", 0.5, true, 0, -sliderRadius, "0", "0.5"},
		{"zero", 0, true, 0, 120, "0", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := trade.New(item.Item{Base: "Ruby Ring", Rarity: "Rare", Mods: []item.Mod{{IDs: []string{"explicit.stat_3299347043"}, Value: &tc.value, Better: 1, Decimal: tc.value == 1.25}}})
			s.SetBounds(trade.BoundSuggested)
			if tc.exact {
				s.SetBounds(trade.BoundExact)
			}
			r := &s.Rows[0]
			r.Max = r.Default(true) // Both handles have been explicitly enabled.
			r.Enabled = true
			d := newDrag(r, sliderCenter+tc.grab, header)
			d.move(sliderCenter + tc.move)
			if r.Min != tc.min || r.Max != tc.max || r.Original() != tc.value {
				t.Fatalf("got %s .. %s, original %g", r.Min, r.Max, r.Original())
			}
			link, err := s.URL("Standard")
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := url.QueryUnescape(link)
			if !strings.Contains(raw, `"value":{"max":`+tc.max+`,"min":`+tc.min+`}`) {
				t.Fatal(raw)
			}
		})
	}
}

func TestSliderSearchBelowTier(t *testing.T) {
	it, err := item.Parse(`Item Class: Rings
Rarity: Rare
Ember Knot
Ruby Ring
--------
{ Crafted Suffix Modifier "of the Hearth" (Tier: 3) — Fire }
+34(31-35)% to Fire Resistance`)
	if err != nil {
		t.Fatal(err)
	}
	s := trade.New(it)
	if len(s.Rows) < 3 || s.Rows[1].Kind != "pseudo" || !s.Rows[2].Secondary() {
		t.Fatal(s.Rows)
	}
	s.Rows[1].Enabled = false
	r := &s.Rows[0]
	r.Enabled = true
	scale := scaleFor(*r)
	if scale.low != 0 || scale.high != 35 || scale.origin != 34 || r.Min != "34" || r.Max != "" {
		t.Fatalf("scale %+v, bounds %q..%q", scale, r.Min, r.Max)
	}
	if scale.value(scale.pixel(34)-2, false) != 34 || scale.value(sliderRight, false) != 35 {
		t.Fatal("both the roll and the upper endpoint must be selectable")
	}
	if scale.pixel(31) != tierStart || scale.pixel(32)-scale.pixel(31) < 15 {
		t.Fatal("tier values are too close together", scale)
	}
	for _, v := range []float64{0, 31, 32, 33, 34, 35} {
		if got := scale.value(scale.pixel(v), false); got != v {
			t.Errorf("cannot select %v, got %v", v, got)
		}
	}
	d := newDrag(r, sliderRight, header)
	if !d.move(sliderRight) || r.Min != "35" || r.Max != "" {
		t.Fatal("clicking the track must only change the active bound", r)
	}
	s.SetBounds(trade.BoundSuggested)
	d = newDrag(r, scale.position(r.Min, sliderLeft)-5, header)
	if !d.move(sliderLeft) || r.Min != "0" || r.Max != "" {
		t.Fatal("cannot drag minimum to zero", r)
	}
	payload, err := s.Payload()
	if err != nil || !strings.Contains(string(payload), `"value":{"min":0}`) {
		t.Fatalf("expected an explicit zero minimum, got %s, %v", payload, err)
	}
	s.SetBounds(trade.BoundExact)
	if r.Min != "34" || r.Max != "34" {
		t.Fatal("exact roll changed", r)
	}
	s.SetBounds(trade.BoundSuggested)
	if r.Min != "31" || r.Max != "" || r.Range == nil || *r.Range != [2]float64{31, 35} {
		t.Fatal("tier preset changed", r)
	}
}

func TestSliderManualBounds(t *testing.T) {
	s := trade.New(item.Item{Level: 82})
	r := &s.Rows[0]
	r.Min, r.Max = "", "200"
	scale := scaleFor(*r)
	if scale.position(r.Min, sliderLeft) != sliderLeft || scale.position(r.Max, sliderRight) != sliderRight {
		t.Fatal(scale)
	}
	d := newDrag(r, sliderRight, header)
	d.move(sliderCenter)
	if r.Min != "" || r.Max != "82" {
		t.Fatal(r)
	}
	s.SetBounds(trade.BoundSuggested)
	if r.Min != "82" || r.Max != "" {
		t.Fatal(r)
	}
}

func TestGrabKeepsFractionalPreset(t *testing.T) {
	s := trade.New(item.Item{Mods: []item.Mod{{IDs: []string{"test"}, Value: new(1.25), Better: 1, Decimal: true}}})
	s.SetBounds(trade.BoundSuggested)
	r := &s.Rows[0]
	x := scaleFor(*r).position(r.Min, sliderLeft) + 2
	d := newDrag(r, x, header)
	if d.move(x) || r.Min != "1.12" {
		t.Fatal("grabbing the handle changed its value", r.Min)
	}
	if !d.move(sliderCenter) || r.Min != "1.25" || r.Max != "" {
		t.Fatal("did not snap", r.Min)
	}
}

func wheelAtField(a *application, x, delta int) {
	u := &a.ui
	sx := uint16(int(u.box.Left) + u.px(x+10))
	sy := uint16(int(u.box.Top) + u.px(header+fieldY+12))
	a.mouseWheel(uintptr(uint16(delta))<<16, uintptr(sx)|uintptr(sy)<<16)
}

func TestWheelRange(t *testing.T) {
	var a application
	u := &a.ui
	u.dpi, u.visible = 96, true
	u.box = rect{Bottom: 960, Right: width}
	u.search = trade.New(item.Item{Class: "Bows", Base: "Spine Bow", Rarity: "Rare", Level: 83})
	u.search.SetBounds(trade.BoundExact)
	u.arrangeFilters()
	r := &u.search.Rows[0]
	wheelAtField(&a, fieldMin, 120)
	if _, err := u.search.Payload(); err != nil || r.Min != "84" || r.Max != "84" || u.filterCount != "1 / 1" {
		t.Fatal(r, err, u.filterCount)
	}
	wheelAtField(&a, fieldMax, -120)
	if r.Min != "83" || r.Max != "83" {
		t.Fatal(r)
	}
	u.search.SetBounds(trade.BoundMin)
	r.Min, r.Max, r.Enabled = "83", "83", true
	a.prices.link = "cached"
	wheelAtField(&a, fieldMin, 120)
	wheelAtField(&a, fieldMax, -120)
	if r.Min != "83" || r.Max != "83" || a.prices.link != "cached" {
		t.Fatal("crossed bounds or discarded results", r)
	}
}

func TestWheelWithoutClick(t *testing.T) {
	for _, dpi := range []int{96, 120, 144, 192} {
		a := application{}
		u := &a.ui
		u.dpi, u.visible = dpi, true
		u.box = rect{Left: -1900, Top: -900, Bottom: 1000}
		u.search = trade.New(item.Item{Level: 82})
		u.arrangeFilters()
		r := &u.search.Rows[0]
		r.Min, r.Max, r.Enabled = "80", "90", false
		a.prices.link = "old"
		wheelAtField(&a, fieldMin, 60)
		wheelAtField(&a, fieldMax, 60)
		if r.Enabled || a.prices.link != "old" {
			t.Fatal("partial steps crossed fields")
		}
		wheelAtField(&a, fieldMax, 60)
		if r.Max != "91" || r.Min != "80" || !r.Enabled || a.prices.link != "" || u.edit != 0 {
			t.Fatal("hovered max", dpi, r)
		}
		wheelAtField(&a, fieldMin, -240)
		if r.Min != "78" || r.Max != "91" {
			t.Fatal("hovered min", dpi, r)
		}
		r.Decimal = true
		wheelAtField(&a, fieldMin, 120)
		if r.Min != "78.01" {
			t.Fatal("decimal step", dpi, r)
		}
	}
}

func TestWheelLinks(t *testing.T) {
	a := application{}
	a.ui.search = trade.New(item.Item{Class: "Body Armours", Base: "Astral Plate", Rarity: "Rare", Sockets: 6, Links: 4})
	for i := range a.ui.search.Rows {
		r := &a.ui.search.Rows[i]
		if r.ColumnKey() != "links" {
			continue
		}
		if up, down := a.ui.steppedBound(r, r.Min, false, 5), a.ui.steppedBound(r, r.Min, false, -9); up != "6" || down != "1" {
			t.Fatal("impossible number of links", up, down)
		}
		return
	}
	t.Fatal("no links filter")
}
