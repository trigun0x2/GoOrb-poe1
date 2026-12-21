package desktop

import (
	"log/slog"

	"golang.org/x/sys/windows"
)

var (
	user             = windows.NewLazySystemDLL("user32.dll")
	getDC            = user.NewProc("GetDC")
	releaseDC        = user.NewProc("ReleaseDC")
	kernel           = windows.NewLazySystemDLL("kernel32.dll")
	shell            = windows.NewLazySystemDLL("shell32.dll")
	gdi              = windows.NewLazySystemDLL("gdi32.dll")
	registerClass    = user.NewProc("RegisterClassW")
	createWindow     = user.NewProc("CreateWindowExW")
	destroyWindow    = user.NewProc("DestroyWindow")
	defWindowProc    = user.NewProc("DefWindowProcW")
	getMessage       = user.NewProc("GetMessageW")
	translateMessage = user.NewProc("TranslateMessage")
	dispatchMessage  = user.NewProc("DispatchMessageW")
	postQuit         = user.NewProc("PostQuitMessage")
	postMessage      = user.NewProc("PostMessageW")
	sendMessage      = user.NewProc("SendMessageW")
	registerMessage  = user.NewProc("RegisterWindowMessageW")
	loadCursor       = user.NewProc("LoadCursorW")
	loadIcon         = user.NewProc("LoadIconW")
	iconFromResource = user.NewProc("CreateIconFromResourceEx")
	loadImage        = user.NewProc("LoadImageW")
	systemMetrics    = user.NewProc("GetSystemMetrics")
	destroyIcon      = user.NewProc("DestroyIcon")
	trayIcon         = shell.NewProc("Shell_NotifyIconW")
	createMenu       = user.NewProc("CreatePopupMenu")
	appendMenu       = user.NewProc("AppendMenuW")
	trackMenu        = user.NewProc("TrackPopupMenu")
	destroyMenu      = user.NewProc("DestroyMenu")
	hookEvent        = user.NewProc("SetWinEventHook")
	unhookEvent      = user.NewProc("UnhookWinEvent")
	setWindowsHook   = user.NewProc("SetWindowsHookExW")
	getClientRect    = user.NewProc("GetClientRect")
	getWindowRect    = user.NewProc("GetWindowRect")
	clientToScreen   = user.NewProc("ClientToScreen")
	removeHook       = user.NewProc("UnhookWindowsHookEx")
	nextHook         = user.NewProc("CallNextHookEx")
	keyState         = user.NewProc("GetAsyncKeyState")
	setWindowRgn     = user.NewProc("SetWindowRgn")
	createRectRgn    = gdi.NewProc("CreateRectRgn")
	combineRgn       = gdi.NewProc("CombineRgn")
	sendInput        = user.NewProc("SendInput")
	getText          = user.NewProc("GetWindowTextW")
	cursorPos        = user.NewProc("GetCursorPos")
	setForeground    = user.NewProc("SetForegroundWindow")
	setFocus         = user.NewProc("SetFocus")
	setTimer         = user.NewProc("SetTimer")
	killTimer        = user.NewProc("KillTimer")
	clipboardWatch   = user.NewProc("AddClipboardFormatListener")
	clipboardUnwatch = user.NewProc("RemoveClipboardFormatListener")
	clipboardSeq     = user.NewProc("GetClipboardSequenceNumber")
	openClipboard    = user.NewProc("OpenClipboard")
	closeClipboard   = user.NewProc("CloseClipboard")
	clipboardData    = user.NewProc("GetClipboardData")
	globalLock       = kernel.NewProc("GlobalLock")
	globalUnlock     = kernel.NewProc("GlobalUnlock")
	globalSize       = kernel.NewProc("GlobalSize")
	moveMemory       = kernel.NewProc("RtlMoveMemory")
	setDPI           = user.NewProc("SetProcessDpiAwarenessContext")
	monitorFromPoint = user.NewProc("MonitorFromPoint")
	monitorInfo      = user.NewProc("GetMonitorInfoW")
	monitorDPI       = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	setWindowPos     = user.NewProc("SetWindowPos")
	showWindow       = user.NewProc("ShowWindow")
	mouseTrack       = user.NewProc("TrackMouseEvent")
	captureMouse     = user.NewProc("SetCapture")
	releaseMouse     = user.NewProc("ReleaseCapture")
	drawIcon         = user.NewProc("DrawIconEx")
	invalidate       = user.NewProc("InvalidateRect")
	updateWindow     = user.NewProc("UpdateWindow")
	beginPaint       = user.NewProc("BeginPaint")
	endPaint         = user.NewProc("EndPaint")
	fillRect         = user.NewProc("FillRect")
	drawText         = user.NewProc("DrawTextW")
	createDC         = gdi.NewProc("CreateCompatibleDC")
	deleteDC         = gdi.NewProc("DeleteDC")
	bitmap           = gdi.NewProc("CreateCompatibleBitmap")
	selectObject     = gdi.NewProc("SelectObject")
	deleteObject     = gdi.NewProc("DeleteObject")
	bitBlt           = gdi.NewProc("BitBlt")
	font             = gdi.NewProc("CreateFontW")
	addFontMemory    = gdi.NewProc("AddFontMemResourceEx")
	textExtent       = gdi.NewProc("GetTextExtentPoint32W")
	roundRect        = gdi.NewProc("RoundRect")
	gradientFill     = windows.NewLazySystemDLL("msimg32.dll").NewProc("GradientFill")
	stockObject      = gdi.NewProc("GetStockObject")
	brushColor       = gdi.NewProc("SetDCBrushColor")
	textColor        = gdi.NewProc("SetTextColor")
	editBackground   = gdi.NewProc("SetBkColor")
	bgMode           = gdi.NewProc("SetBkMode")
)

type point struct{ x, y int32 }
type rect = windows.Rect
type message struct {
	hwnd    uintptr
	msg     uint32
	w, l    uintptr
	time    uint32
	pt      point
	private uint32
}
type wndClass struct {
	style                              uint32
	callback                           uintptr
	extra, windowExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type notifyIcon struct {
	size                uint32
	hwnd                uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	version             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloon             uintptr
}
type paintStruct struct {
	dc              uintptr
	erase           int32
	area            rect
	restore, update int32
	reserved        [32]byte
}
type keyInput struct {
	kind        uint32
	pad         uint32
	vk, scan    uint16
	flags, time uint32
	extra       uintptr
	tail        [8]byte
}

// KBDLLHOOKSTRUCT, valid only for the duration of the keyboard callback.
type keyboardEvent struct {
	vk, scan, flags, time uint32
	extra                 uintptr
}
type tracking struct {
	size, flags uint32
	hwnd        uintptr
	hover       uint32
}
type monitor struct {
	size         uint32
	bounds, work rect
	flags        uint32
}

func showMessage(title, text string, flags uint32) int32 {
	answer, err := windows.MessageBox(0, wide(text), wide(title), flags)
	if err != nil {
		slog.Warn("show message box", "error", err)
	}
	return answer
}

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func foreground() uintptr   { return uintptr(windows.GetForegroundWindow()) }
