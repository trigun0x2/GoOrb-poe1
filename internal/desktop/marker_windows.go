package desktop

import (
	"log/slog"
	"math"
	"unsafe"
)

var (
	createDIBSection    = gdi.NewProc("CreateDIBSection")
	updateLayeredWindow = user.NewProc("UpdateLayeredWindow")
)

// One owned, click-through popup. Its bitmap only changes with DPI.
type itemMarker struct {
	hwnd   uintptr
	radius int
}

func (m *itemMarker) hide() {
	if m.hwnd != 0 {
		showWindow.Call(m.hwnd, 0)
	}
}

func (m *itemMarker) close() {
	if m.hwnd != 0 {
		destroyWindow.Call(m.hwnd)
		*m = itemMarker{}
	}
}

func (m *itemMarker) show(owner uintptr, origin point, radius int) {
	radius = max(7, min(radius, 40))
	if m.hwnd == 0 {
		// WS_EX_NOACTIVATE | LAYERED | TOOLWINDOW | TRANSPARENT. The mouse
		// reaches the game even on fully opaque pixels.
		const style = 0x080800a0
		h, _, err := createWindow.Call(style, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 1, 1, owner, 0, 0, 0)
		if h == 0 {
			slog.Warn("create item marker", "error", err)
			return
		}
		m.hwnd = h
	}
	if m.radius != radius {
		if !m.draw(radius) {
			slog.Warn("draw item marker")
			m.close()
			return
		}
		m.radius = radius
	}
	x, y := origin.x-int32(radius), origin.y-int32(radius)
	// HWND_TOPMOST, SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW
	if ok, _, err := setWindowPos.Call(m.hwnd, ^uintptr(0), uintptr(x), uintptr(y), 0, 0, 0x51); ok == 0 {
		slog.Warn("place item marker", "error", err)
		m.hide()
	}
}

func (m *itemMarker) draw(radius int) bool {
	side := 2*radius + 1
	dc, _, _ := createDC.Call(0)
	if dc == 0 {
		return false
	}
	defer deleteDC.Call(dc)
	// Top-down 32-bit BGRA DIB, one plane.
	header := [10]uint32{40, uint32(side), uint32(-side), 0x00200001}
	var bits unsafe.Pointer
	bmp, _, _ := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&header[0])), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return false
	}
	defer deleteObject.Call(bmp)
	if bits == nil {
		return false
	}
	old, _, _ := selectObject.Call(dc, bmp)
	if old == 0 {
		return false
	}
	defer selectObject.Call(dc, old)
	pixels := unsafe.Slice((*uint32)(bits), side*side)
	for i := range pixels {
		d := math.Hypot(float64(i%side-radius), float64(i/side-radius))
		pixels[i] = markerPixel(d, float64(radius))
	}
	size := point{int32(side), int32(side)}
	var src point
	blend := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, per-pixel alpha
	ok, _, _ := updateLayeredWindow.Call(m.hwnd, 0, 0, uintptr(unsafe.Pointer(&size)), dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	return ok != 0
}

// Antialiased gold dot and ring with a dark keyline on both sides.
// UpdateLayeredWindow expects colour channels premultiplied by alpha.
func markerPixel(distance, radius float64) uint32 {
	edge := math.Min(distance-0.23*radius, math.Abs(distance-0.76*radius)-0.09*radius)
	gold := min(1.0, max(0.0, 0.5-edge))
	alpha := min(1.0, max(0.0, 0.5+0.14*radius-edge))
	channel := func(dark, light float64) uint32 { return uint32(alpha*(dark+gold*(light-dark)) + 0.5) }
	return uint32(255*alpha+0.5)<<24 | channel(18, 255)<<16 | channel(12, 219)<<8 | channel(6, 76)
}
