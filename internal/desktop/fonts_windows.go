package desktop

import (
	_ "embed"
	"log/slog"
	"sync"
	"unicode/utf16"
	"unsafe"
)

//go:embed assets/montserrat/Montserrat-Regular.ttf
var montserratRegular []byte

//go:embed assets/montserrat/Montserrat-SemiBold.ttf
var montserratSemiBold []byte

//go:embed assets/montserrat/OFL.txt
var fontLicense string

// GDI copies the bytes and keeps the private faces until the process exits.
var priceFonts = sync.OnceValue(func() [2]string {
	names := [2]string{"Segoe UI", "Segoe UI Semibold"}
	for i, data := range [][]byte{montserratRegular, montserratSemiBold} {
		var count uint32
		handle, _, _ := addFontMemory.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, uintptr(unsafe.Pointer(&count)))
		if handle != 0 && count > 0 {
			names[i] = [2]string{"Montserrat", "Montserrat SemiBold"}[i]
		} else {
			slog.Warn("could not register embedded font", "fallback", names[i])
		}
	}
	slog.Info("price check fonts", "faces", names)
	return names
})

const symbolFont = 8
const actionFont = 9
const navigationFont = 10

// Small chevrons from Segoe MDL2 Assets.
const (
	chevronDown  = "\ue96e"
	chevronUp    = "\ue96d"
	chevronRight = "\ue970"
)

func (u *canvas) createFonts() {
	faces := priceFonts()
	for i, size := range [...]int{14, 19, 12, 13, 14, 13, 11, 15, 14, 16, 12} {
		name := faces[0]
		switch i {
		case 1, 3, 4, 6, 7:
			name = faces[1]
		case symbolFont:
			name = "Segoe UI Symbol"
		case actionFont, navigationFont:
			name = "Segoe MDL2 Assets"
		}
		u.fonts[i], _, _ = font.Call(uintptr(-u.px(size)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(name))))
	}
}

func (u *canvas) textWidth(style int, s string) int {
	if s == "" {
		return 0
	}
	selectObject.Call(u.dc, u.fonts[style])
	var extent point
	textExtent.Call(u.dc, uintptr(unsafe.Pointer(wide(s))), uintptr(utf16Len(s)), uintptr(unsafe.Pointer(&extent)))
	return (int(extent.x)*96 + u.dpi - 1) / u.dpi
}

// Draw a line with emphasized rolls and report whether any text was clipped.
func (u *overlay) modifierText(y, end int, label string, fg uintptr) bool {
	numbers, style := fg, 5
	if fg == white {
		numbers, style = 0xffffff, 3
	}
	return u.rollText(u.area(labelLeft, y+8, end-labelLeft, 22), label, style, fg, numbers)
}

func (u *canvas) rollText(box rect, label string, style int, fg, numbers uintptr) bool {
	start, face := 0, -1
	run := func(to int) bool {
		s := label[start:to]
		p := wide(s)
		selectObject.Call(u.dc, u.fonts[face])
		var extent point
		textExtent.Call(u.dc, uintptr(unsafe.Pointer(p)), uintptr(utf16Len(s)), uintptr(unsafe.Pointer(&extent)))
		colorRun := fg
		if face == 3 {
			colorRun = numbers
		}
		textColor.Call(u.dc, color(colorRun))
		drawText.Call(u.dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), 0x8824)
		box.Left += extent.x
		return box.Left < box.Right
	}
	for pos, r := range label {
		next := style
		if r >= '0' && r <= '9' || (r == '+' || r == '-' || r == '.') && pos+1 < len(label) && label[pos+1] >= '0' && label[pos+1] <= '9' {
			next = 3
		} else if r == '%' && face == 3 {
			next = 3
		} else if r == ' ' && face >= 0 {
			next = face
		}
		if next == face {
			continue
		}
		if pos > 0 && !run(pos) {
			return true // Another run remains, but there is no space left.
		}
		start, face = pos, next
	}
	if face >= 0 {
		run(len(label))
	}
	return box.Left > box.Right
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
