package desktop

import (
	"log/slog"
	"unsafe"
)

// canvas owns the GDI back buffer and fonts for one window.
type canvas struct {
	dpi                       int
	bufferWidth, bufferHeight int
	fonts                     [actionFont + 1]uintptr
	dc, bmp, old              uintptr
}

func (u *canvas) px(n int) int { return (n*u.dpi + 48) / 96 }

func (u *canvas) init(dpi int) {
	u.dpi = dpi
	u.createFonts()
}

func (u *canvas) release() {
	u.releaseBuffer()
	for i, f := range u.fonts {
		if f != 0 {
			deleteObject.Call(f)
			u.fonts[i] = 0
		}
	}
}
func (u *canvas) releaseBuffer() {
	if u.dc != 0 {
		selectObject.Call(u.dc, u.old)
		deleteObject.Call(u.bmp)
		deleteDC.Call(u.dc)
		u.dc = 0
	}
}
func (u *canvas) resizeBuffer(w, h int) {
	if u.bufferWidth != w || u.bufferHeight != h {
		u.releaseBuffer()
		u.bufferWidth, u.bufferHeight = w, h
	}
}

func (u *canvas) buffer(dc uintptr) bool {
	if u.dc == 0 {
		u.dc, _, _ = createDC.Call(dc)
		u.bmp, _, _ = bitmap.Call(dc, uintptr(u.bufferWidth), uintptr(u.bufferHeight))
		if u.dc == 0 || u.bmp == 0 {
			if u.bmp != 0 {
				deleteObject.Call(u.bmp)
			}
			if u.dc != 0 {
				deleteDC.Call(u.dc)
			}
			u.dc = 0
			slog.Error("GDI back buffer unavailable")
			return false
		}
		u.old, _, _ = selectObject.Call(u.dc, u.bmp)
		bgMode.Call(u.dc, 1)
	}
	return true
}

const (
	white     = 0xf1f3f5
	dim       = 0xabb6c3
	red       = 0xff6368
	dark      = 0x14191f
	panel     = 0x1c222b
	lineColor = 0x333e49
	mint      = 0x77e3c2
	gold      = 0xf4c783
	selected  = 0x1a2a29
)

func color(rgb uintptr) uintptr { return rgb>>16 | rgb&0xff00 | (rgb&255)<<16 }
func (u *canvas) area(x, y, w, h int) rect {
	return rect{Left: int32(u.px(x)), Top: int32(u.px(y)), Right: int32(u.px(x + w)), Bottom: int32(u.px(y + h))}
}
func (u *canvas) fill(x, y, w, h int, rgb uintptr) {
	r := u.area(x, y, w, h)
	brush, _, _ := stockObject.Call(18)
	brushColor.Call(u.dc, color(rgb))
	fillRect.Call(u.dc, uintptr(unsafe.Pointer(&r)), brush)
}
func (u *canvas) text(x, y, w, h, style int, rgb uintptr, s string, center bool) {
	r := u.area(x, y, w, h)
	selectObject.Call(u.dc, u.fonts[style])
	textColor.Call(u.dc, color(rgb))
	flags := uintptr(0x8824) // single line, vertical centre, ellipsis, literal ampersands
	if center {
		flags++
	}
	drawText.Call(u.dc, uintptr(unsafe.Pointer(wide(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}

func (u *canvas) rounded(x, y, w, h int, rgb uintptr) {
	r := u.area(x, y, w, h)
	brush, _, _ := stockObject.Call(18) // DC_BRUSH
	pen, _, _ := stockObject.Call(8)    // NULL_PEN
	oldBrush, _, _ := selectObject.Call(u.dc, brush)
	oldPen, _, _ := selectObject.Call(u.dc, pen)
	brushColor.Call(u.dc, color(rgb))
	diameter := uintptr(u.px(8))
	roundRect.Call(u.dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right+1), uintptr(r.Bottom+1), diameter, diameter)
	selectObject.Call(u.dc, oldPen)
	selectObject.Call(u.dc, oldBrush)
}
