package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func containsPoint(b rect, p point) bool {
	return p.x >= b.Left && p.x < b.Right && p.y >= b.Top && p.y < b.Bottom
}

// Get the client area in physical desktop pixels, excluding title bars and
// window borders. Keep the overlay on the monitor where the check started.
func gameArea(hwnd uintptr, monitor rect, origin point) rect {
	if hwnd == 0 {
		return monitor
	}
	var client rect
	var top point
	if ok, _, _ := getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return monitor
	}
	if ok, _, _ := clientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&top))); ok == 0 {
		return monitor
	}
	area := rect{
		Left: max(top.x, monitor.Left), Top: max(top.y, monitor.Top),
		Right: min(top.x+client.Right, monitor.Right), Bottom: min(top.y+client.Bottom, monitor.Bottom),
	}
	if !containsPoint(area, origin) || area.Right-area.Left < width/2 || area.Bottom-area.Top < (header+footer+rowHeight)/2 {
		return monitor
	}
	return area
}

// PoE 2's side panel is about 986 pixels wide at 1600 pixels of client height.
// Choose the side once, from the item position before the clipboard round trip.
func panelX(area rect, origin point, panelWidth int32) int32 {
	inset := min(((area.Bottom-area.Top)*986+800)/1600, area.Right-area.Left-panelWidth)
	if origin.x-area.Left > (area.Right-area.Left)/2 {
		return area.Right - inset - panelWidth
	}
	return area.Left + inset
}

func (u *overlay) movedAway(origin, p point, ctrl bool) bool {
	if ctrl || containsPoint(u.box, p) {
		return false
	}
	dx, dy := int64(p.x)-int64(origin.x), int64(p.y)-int64(origin.y)
	limit := int64(u.px(40))
	return dx*dx+dy*dy > limit*limit
}

// Only watch while crossing from the item to the popup. MSLLHOOKSTRUCT starts
// with POINT. Never consume mouse input or manipulate the game window.
func onApproach(code int32, msg uintptr, p *point) uintptr {
	a := &app
	if code == 0 && msg == 0x200 && a.approachHook != 0 && a.ui.movedAway(a.prices.origin, *p, pressed(0x11)) {
		postMessage.Call(a.hwnd, wmMovedAway, a.generation, 0)
	}
	result, _, _ := nextHook.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(p)))
	return result
}

func (a *application) stopApproach() {
	if a.approachHook != 0 {
		removeHook.Call(a.approachHook)
		a.approachHook = 0
	}
}

func (a *application) beginApproach() error {
	const whMouseLL = 14
	hook, err := installInputHook(whMouseLL, windows.NewCallback(onApproach))
	a.approachHook = hook
	return err
}
