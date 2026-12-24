package desktop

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

// The side panel of the game is about 986 pixels wide at 1600 pixels of client height.
// Choose the side once, from the item position before the clipboard round trip.
func panelX(area rect, origin point, panelWidth int32) int32 {
	inset := min(((area.Bottom-area.Top)*986+800)/1600, area.Right-area.Left-panelWidth)
	if origin.x-area.Left > (area.Right-area.Left)/2 {
		return area.Right - inset - panelWidth
	}
	return area.Left + inset
}

// A low-level click may arrive before WM_MOVE updates the layout rectangle.
// Check the actual desktop bounds on button presses, never on mouse moves.
func (a *application) containsClick(p point) bool {
	var b rect
	if ok, _, _ := getWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&b))); ok == 0 {
		b = a.ui.windowBox()
	}
	return containsPoint(a.ui.mainBox(b), p) || containsPoint(a.ui.sideBox(), point{p.x - b.Left, p.y - b.Top})
}

func (a *application) outsideClick(msg uintptr, p point) bool {
	switch msg {
	case 0x201, 0x204, 0x207, 0x20b: // WM_L/R/M/XBUTTONDOWN
		return a.ui.visible && !a.ui.altHidden && !a.containsClick(p) && !a.overPin(p)
	}
	return false
}

// A click on the game need not change focus. Observe it only while the panel
// is open and always pass it through. MSLLHOOKSTRUCT starts with screen POINT.
func onOverlayMouse(code int32, msg uintptr, p *point) uintptr {
	a := &app
	if code == 0 && a.outsideHook != 0 && a.outsideClick(msg, *p) {
		postMessage.Call(a.hwnd, wmDismiss, a.generation, 0)
	}
	result, _, _ := nextHook.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(p)))
	return result
}

func (a *application) overPin(p point) bool {
	for _, pin := range a.pins {
		if pin.containsClick(p) {
			return true
		}
	}
	return false
}

func (a *application) stopWatchingClicks() {
	if a.outsideHook != 0 {
		removeHook.Call(a.outsideHook)
		a.outsideHook = 0
	}
}

func (a *application) watchOutsideClicks() error {
	const whMouseLL = 14
	hook, err := installInputHook(whMouseLL, windows.NewCallback(onOverlayMouse))
	a.outsideHook = hook
	return err
}
