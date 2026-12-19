package main

import (
	"net/url"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestSlider(t *testing.T) {
	for _, tc := range []struct {
		name       string
		value      float64
		exact      bool
		grab, move int
		min, max   string
	}{
		{"lower snaps", 100, false, -24, -6, "100", "110"},
		{"upper snaps", 100, false, 24, 7, "90", "100"},
		{"upper outside magnet", 100, false, sliderRadius / 5, sliderRadius / 10, "90", "105"},
		{"lower cannot cross", 100, false, -24, 120, "110", "110"},
		{"upper cannot cross", 100, false, 24, -120, "90", "90"},
		{"exact left", 100, true, 0, -sliderRadius / 2, "75", "100"},
		{"exact right", 100, true, 0, sliderRadius / 2, "100", "125"},
		{"negative", -20, false, 24, 4, "-22", "-20"},
		{"decimal", 1.25, false, -15, -4, "1.25", "1.38"},
		{"zero", 0, true, 0, 120, "0", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := trade.New(item.Item{Base: "Ruby Ring", Rarity: "Rare", Mods: []item.Mod{{IDs: []string{"explicit.stat_3299347043"}, Value: &tc.value, Better: 1, Decimal: tc.value == 1.25}}})
			s.SetExact(tc.exact)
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
	s.SetExact(false)
	if r.Min != "82" || r.Max != "" {
		t.Fatal(r)
	}
}

func TestGrabKeepsFractionalPreset(t *testing.T) {
	s := trade.New(item.Item{Mods: []item.Mod{{IDs: []string{"test"}, Value: new(1.25), Better: 1, Decimal: true}}})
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
