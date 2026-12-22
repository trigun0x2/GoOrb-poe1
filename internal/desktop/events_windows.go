package desktop

import (
	"log/slog"
	"unsafe"
)

const (
	wmDestroy         = 0x02
	wmSetFocus        = 0x07
	wmSetText         = 0x0c
	wmSetFont         = 0x30
	swpKeepFocus      = 0x14 // SWP_NOZORDER | SWP_NOACTIVATE
	wmPaint           = 0x0f
	wmEraseBackground = 0x14
	wmKeyDown         = 0x100
	wmSysKeyDown      = 0x104
	wmCommand         = 0x111
	wmEditColor       = 0x133
	wmMouseMove       = 0x200
	wmLeftUp          = 0x202
	wmMouseWheel      = 0x20a
	wmMouseLeave      = 0x2a3
	wmDPIChanged      = 0x2e0
	enSetFocus        = 0x100
	enChange          = 0x300
	keyWasDown        = 1 << 30
	vkTab             = 0x09
	vkEnter           = 0x0d
	vkShift           = 0x10
	vkSpace           = 0x20
	vkEnd             = 0x23
	vkHome            = 0x24
	vkLeft            = 0x25
	vkUp              = 0x26
	vkDown            = 0x28
)

const (
	wmTray              = 0x8001
	wmOpened            = 0x8002
	wmShortcut          = 0x8003
	wmHideoutSkipped    = 0x800a
	wmChatGuard         = 0x800b
	wmDismiss           = 0x8005
	wmInspect           = 0x8008
	wmDiagnosticsClosed = 0x8009
	vkEscape            = 0x1b
	timerCopy           = 1
	timerClient         = 5
	timerBlur           = 6
	timerShortcut       = 7
)

func wndProc(h, msg, w, l uintptr) uintptr {
	a := &app
	if pin := a.pins[h]; pin != nil {
		a = pin
		switch msg {
		// WS_THICKFRAME provides native sizing, but GoOrb paints every pixel.
		// DefWindowProc would paint a light frame over the client after sizing.
		case 0x83, 0x85: // WM_NCCALCSIZE, WM_NCPAINT
			return 0
		case 0x86: // WM_NCACTIVATE: process activation without frame painting.
			result, _, _ := defWindowProc.Call(h, msg, w, ^uintptr(0))
			return result
		case 0x24: // WM_GETMINMAXINFO: ptMinTrackSize follows three POINTs.
			size := pin.ui.pinMinimum()
			moveMemory.Call(l+3*unsafe.Sizeof(size), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size))
			return 0
		case 0x214: // WM_SIZING, only sent for interactive resizes.
			pin.ui.userSized = true
		case 0x05: // WM_SIZE
			if w != 1 && pin.ui.visible {
				pin.resizePin()
			}
			return 0
		}
	}
	switch msg {
	case 0x10: // WM_CLOSE
		if a.parent != nil {
			a.closePin()
		} else if a.settings.binding != nil || a.settings.sellerEditor != nil {
			// A dev restart can arrive while recording a shortcut without an EDIT control.
			setForeground.Call(a.settings.hwnd)
		} else {
			postQuit.Call(0)
		}
	case 0x84: // WM_NCHITTEST: Windows handles dragging by the title bar.
		if a.ui.visible && a.hwnd == h {
			pt := point{int32(int16(l)), int32(int16(l >> 16))}
			if a.parent != nil {
				if edge := a.ui.resizeHit(pt); edge != 0 {
					return edge
				}
			}
			if a.ui.titleHit(pt) {
				u := &a.ui
				if a.parent == nil && u.stash == nil && u.search.Item.Base != "" {
					x, y := u.logical(int(pt.x-u.box.Left)), u.logical(int(pt.y-u.box.Top))
					if m, _ := u.menuHit(x, y); m == leagueMenu || u.menu != noMenu {
						return 1
					}
				}
				return 2 // HTCAPTION
			}
		}
		return 1 // HTCLIENT
	case 0x03: // WM_MOVE
		if a.hwnd == h && a.ui.visible {
			var b rect
			if ok, _, _ := getWindowRect.Call(h, uintptr(unsafe.Pointer(&b))); ok != 0 {
				a.ui.box = a.ui.mainBox(b)
			}
		}
	case wmTray:
		if l == wmLeftUp { // WM_LBUTTONUP
			a.openSettings()
		} else if l == 0x205 {
			a.menu()
		} else if l == 0x405 && a.balloonClick != nil { // NIN_BALLOONUSERCLICK
			click := a.balloonClick
			a.balloonClick = nil
			click()
		}
	case wmUpdate:
		a.receiveUpdate()
	case wmLogin:
		a.receiveLogin()
	case wmDiagnosticsClosed:
		select {
		case err := <-a.diagnostics:
			a.diagnostics = nil
			a.settings.redraw()
			if err != nil {
				slog.Warn("trade diagnostics closed", "error", err)
				a.notify("GoOrb · Ping Trade", a.language().Text("Could not open the console.", "Не удалось открыть консоль."), 2, nil)
			}
		default:
		}
	case wmMarket:
		select {
		case r := <-a.inbox:
			a.marketResult(r)
		default:
		}
	case wmShortcut:
		a.dispatchShortcut(w, uint32(l))
	case wmChatGuard:
		reason := "chat toggle"
		switch l {
		case 1:
			reason = "cancel"
		case 2:
			reason = "possible draft after returning"
		}
		slog.Info("chat guard", "active", w != 0, "reason", reason)
	case wmHideoutSkipped:
		if w == a.keyHook && w != 0 && foreground() == a.game {
			slog.Info("hideout shortcut skipped", "reason", hideoutSkip(l).String())
			if hideoutSkip(l) == hideoutChat && a.chat.guarded() {
				a.notify("GoOrb · /hideout", a.language().Text(
					"Chat may be open. Press Esc in the game and retry the shortcut.",
					"Возможно, открыт чат. Нажмите Esc в игре и повторите команду."), 1, nil)
			}
		}
	case wmInspect:
		if w == a.generation && a.game != 0 && foreground() == a.game {
			a.setAltHidden(l != 0)
		}
	case wmDismiss:
		if w == a.generation && a.ui.visible {
			reason := "outside click"
			if l == vkEscape {
				reason = "Esc"
			}
			slog.Info("panel dismissed", "reason", reason)
			a.hide()
		}
	case wmKeyDown: // WM_KEYDOWN when focus stayed in GoOrb after an edit.
		if w == vkEscape && l&keyWasDown == 0 && a.parent == nil && a.ui.visible && activeModifiers() == 0 {
			a.hide()
			return 0
		}
		result, _, _ := defWindowProc.Call(h, msg, w, l)
		return result
	case 0x31d:
		a.received()
	case 0x113:
		if w == timerShortcut && !a.shortcutDeadline.IsZero() {
			a.runQueuedShortcut()
		}
		if w == timerBlur && a.blurPending {
			a.updateFocus(foreground(), true)
		}
		if w == timerClient && !a.demo && a.parent == nil {
			for _, pin := range a.pins {
				pin.tickOfferLimit()
			}
			if a.ui.visible && a.ui.drag.row == nil && (a.ui.limitBar > 0 || a.ui.limitSide != (rect{})) {
				a.resizeLimitSide()
				a.redraw()
			} else if a.ui.visible && a.prices.loading && a.cancelOffers == nil {
				a.redraw()
			}
			if target := foreground(); target != a.game && (a.game != 0 || nativeGameWindow(target)) {
				a.focusChanged()
			} else if a.game != 0 && a.ui.altHidden && !pressed(vkAlt) {
				// Recover if Windows dropped the key-up during a focus transition.
				a.setAltHidden(false)
			}
		}
		if w == timerUpdate {
			a.checkUpdate(false)
		}
		if w == timerHover {
			a.startPrice()
		}
		if w == timerOffers && a.cancelOffers != nil {
			a.redraw()
		}
		if w == timerCopy && a.pending {
			a.received()
		}
	case wmPaint:
		a.paint(h)
	case wmEraseBackground:
		return 1
	case 0x21:
		return 3 // MA_NOACTIVATE. Only a deliberate number edit takes focus.
	case wmMouseMove:
		if a.ui.altHidden {
			return 0
		}
		x, y := int(int16(l))-a.ui.mainInset(), int(int16(l>>16))
		a.hoverMenu(x, y)
		a.priceHover(x, y)
		a.hoverFilter(x, y)
		if a.ui.drag.row != nil {
			if w&1 == 0 {
				a.endDrag()
			} else {
				a.moveDrag(x)
			}
		} else if a.ui.visible && !a.ui.tracking {
			t := tracking{size: uint32(unsafe.Sizeof(tracking{})), flags: 2, hwnd: h}
			ok, _, _ := mouseTrack.Call(uintptr(unsafe.Pointer(&t)))
			a.ui.tracking = ok != 0
		}
	case wmMouseLeave: // WM_MOUSELEAVE ends hover, not the price check.
		a.ui.tracking = false
		if a.ui.altHidden {
			return 0
		}
		a.hoverMenu(-1, -1)
		a.priceHover(-1, -1)
		a.hoverFilter(-1, -1)
	case 0x201:
		x := int(int16(l)) - a.ui.mainInset()
		pt := point{int32(int16(l)), int32(int16(l >> 16))}
		if r := a.ui.compareSide; containsPoint(r, pt) {
			if pt.x >= r.Right-int32(a.ui.px(36)) && pt.y < r.Top+int32(a.ui.px(titleHeight)) {
				a.setComparison(nil)
				a.redraw()
			}
		} else if a.ui.sideBox() == (rect{}) || x >= 0 && x < a.ui.px(width) {
			a.click(x, int(int16(l>>16)))
		}
	case 0x204: // WM_RBUTTONDOWN
		if a.ui.menu != noMenu {
			a.ui.closePriceMenu()
			a.redraw()
			return 0
		}
		if u := &a.ui; a.parent == nil && u.visible && u.exchange == "" && u.drag.row == nil {
			a.clickFilter(u.logical(int(int16(l))-u.mainInset()), u.logical(int(int16(l>>16))), true)
		}
	case 0x202: // WM_LBUTTONUP
		if a.ui.drag.row != nil {
			a.moveDrag(int(int16(l)) - a.ui.mainInset())
			a.endDrag()
		}
	case 0x1f, 0x215: // WM_CANCELMODE, WM_CAPTURECHANGED
		a.endDrag()
	case wmMouseWheel:
		a.mouseWheel(w, l)
	case wmCommand:
		if l != 0 && l == a.ui.edit {
			switch w >> 16 {
			case 0x200: // EN_KILLFOCUS
				a.finishEdit(true)
				a.redraw()
			case enChange: // EN_CHANGE
				a.ui.exactPeer = nil // Manual typing edits one field again.
				if a.ui.exchange == "" {
					if a.prices.hover {
						setTimer.Call(a.hwnd, timerHover, hoverDelay, 0)
					}
					a.redraw()
				}
			}
		}
	case wmEditColor: // WM_CTLCOLOREDIT
		if a.ui.stash != nil {
			textColor.Call(w, color(white))
			editBackground.Call(w, color(panel))
			brushColor.Call(w, color(panel))
			brush, _, _ := stockObject.Call(18)
			return brush
		}
		result, _, _ := defWindowProc.Call(h, msg, w, l)
		return result
	case wmOpened:
		a.opening = false
		if w == a.generation {
			a.ui.status = idleStatus
			if l != 0 {
				a.ui.status = a.language().Text("Could not open browser", "Не удалось открыть браузер")
			}
			a.redraw()
		}
	default:
		if msg == a.taskbar && msg != 0 {
			trayIcon.Call(0, uintptr(unsafe.Pointer(&a.tray)))
			return 0
		}
		r, _, _ := defWindowProc.Call(h, msg, w, l)
		return r
	}
	return 0
}
