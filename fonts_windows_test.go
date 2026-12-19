package main

import (
	"golang.org/x/sys/windows"
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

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
