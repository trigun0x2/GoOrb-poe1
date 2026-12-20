package desktop

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/trade"
	"golang.org/x/sys/windows"
)

func TestModifierTooltip(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dc, _, _ := getDC.Call(0)
	if dc == 0 {
		t.Fatal("no DC")
	}
	defer releaseDC.Call(0, dc)
	const bleeding = "Monsters have 15% chance to inflict Bleeding on Hit"
	u := overlay{}
	defer u.release()
	u.search.Rows = []trade.Row{{}}
	for _, dpi := range []int{96, 120, 144, 192} {
		u.prepare(dpi, 600)
		if !u.buffer(dc) {
			t.Fatal("no drawing buffer")
		}
		for _, option := range rarityOptions {
			for _, label := range []string{option.en, option.ru} {
				if w := u.textWidth(6, label); w+2 > option.right-option.left {
					t.Errorf("DPI %d, rarity %q needs %d, available %d", dpi, label, w, option.right-option.left)
				}
			}
		}
		line := filterLine{top: header, fields: true}
		if _, tail := u.splitLabel(bleeding, thresholdLeft-4-labelLeft); tail == "" {
			t.Fatal("expected the waystone modifier to wrap", dpi)
		}
		for _, tc := range []struct {
			label, source string
			mods, tooltip bool
		}{
			{"Waystone tier 15", "", false, false},
			{bleeding, bleeding, false, false},
			{"Монстры наносят 19% урона в виде дополнительного урона молнией", "", false, false},
			{strings.Repeat(bleeding+" ", 4), "", false, true},
			{strings.Repeat("W", 80), "", false, true},
			{bleeding, bleeding, true, false},
			{bleeding, strings.Replace(bleeding, "15%", "15(10-20)%", 1), true, true},
		} {
			u.showMods = tc.mods
			u.search.Rows[0] = trade.Row{Label: tc.label, SourceText: tc.source}
			u.drawRow(&line)
			if line.tooltip != tc.tooltip {
				t.Errorf("DPI %d, %q, mods %t: tooltip = %t", dpi, tc.label, tc.mods, line.tooltip)
			}
		}
	}
}

func TestEmbeddedMontserrat(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !strings.Contains(fontLicense, "SIL OPEN FONT LICENSE Version 1.1") {
		t.Fatal("missing license")
	}
	u := overlay{}
	u.prepare(96, 800)
	defer u.release()
	dc, _, _ := createDC.Call(0)
	if dc == 0 {
		t.Fatal("no DC")
	}
	defer deleteDC.Call(dc)
	u.dc = dc
	defer func() { u.dc = 0 }()
	const label = "28% increased Cooldown Recovery Rate for Grenade Skills"
	first, tail := u.splitLabel(label, thresholdLeft-labelLeft-6)
	if first+" "+tail != label || tail == "" || u.textWidth(5, tail)+u.textWidth(6, "implicit")+16 > thresholdLeft-labelLeft {
		t.Fatal("modifier does not fit", first, tail)
	}
	for style, want := range map[int]string{5: "Montserrat", 3: "Montserrat SemiBold"} {
		selectObject.Call(dc, u.fonts[style])
		var actual [80]uint16
		gdi.NewProc("GetTextFaceW").Call(dc, 80, uintptr(unsafe.Pointer(&actual[0])))
		if got := windows.UTF16ToString(actual[:]); got != want {
			t.Errorf("want %s, got %s", want, got)
		}
		const sample = "АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯабвгдеёжзийклмнопрстуфхцчшщъыьэюяReady0123456789±%"
		var glyphs [len(sample)]uint16
		n, _, _ := gdi.NewProc("GetGlyphIndicesW").Call(dc, uintptr(unsafe.Pointer(wide(sample))), uintptr(utf16Len(sample)), uintptr(unsafe.Pointer(&glyphs[0])), 1)
		if n != uintptr(utf16Len(sample)) {
			t.Fatal("glyph check failed", n)
		}
		for i, g := range glyphs[:n] {
			if g == 0xffff {
				t.Errorf("%s missing %c", want, []rune(sample)[i])
			}
		}
	}
}
