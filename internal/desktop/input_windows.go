package desktop

import (
	"errors"
	"log/slog"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"golang.org/x/sys/windows"
)

func onForeground(_, _, _, _, _, _, _ uintptr) uintptr {
	app.focusChanged()
	return 0
}

func pid(h uintptr) uint32 {
	var id uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(h), &id); err != nil {
		return 0
	}
	return id
}

// Decide ownership on the first keydown. Releasing Ctrl early must not turn
// a consumed repeat into movement, nor should Ctrl interrupt an existing move.
type keyShortcut struct {
	key            uint32
	held, consumed bool
}

func (s *keyShortcut) handle(event *keyboardEvent, modifiersMatch bool) (consume, trigger bool) {
	const injected, keyUp = 0x10, 0x80
	if event.vk != s.key || event.flags&injected != 0 {
		return false, false
	}
	if event.flags&keyUp != 0 {
		consume = s.consumed
		s.held, s.consumed = false, false
		return consume, false
	}
	if s.held {
		return s.consumed, false
	}
	s.held, s.consumed = true, modifiersMatch
	return modifiersMatch, modifiersMatch
}

func (a *application) shortcutFor(key uint32) *keyShortcut {
	if key == 0 {
		return nil
	}
	if key == a.shortcut.key {
		return &a.shortcut
	}
	if key == a.instaShortcut.key {
		return &a.instaShortcut
	}
	if key == a.stashShortcut.key {
		return &a.stashShortcut
	}
	if key == a.boundShortcut.key {
		return &a.boundShortcut
	}
	for i := range a.commandShortcuts {
		if a.commandShortcuts[i].key == key {
			return &a.commandShortcuts[i]
		}
	}
	return a.customKeys[key]
}

func (a *application) shortcutAction(key uint32, mods uint8) (string, bool) {
	keys := a.shortcuts()
	c := chord{key, mods}
	// Enter only approximates chat state. Opening the picker sends no text.
	// Keep printable keys available for typing and guard insertion in applyStash.
	// After a focus switch, leave printable keys available to a possible draft.
	functionKey := key >= vkF1 && key < vkF1+12
	guarded := a.chat.guarded() || a.chat == chatUncertain && !functionKey
	if key != 0 && (keys.priceCheck(c) || c == keys.Regex) && (!guarded || mods == modCtrl) {
		return "", true
	}
	if guarded {
		return "", false
	}
	if keys.boundRegex(c) {
		return "", true
	}
	if mods == 0 {
		for i, s := range a.commandShortcuts {
			if key == s.key {
				return chatCommands[i], true
			}
		}
	}
	cmd, ok := a.customActions[c]
	return cmd, ok
}

func (a *application) consumeEscape(event *keyboardEvent) bool {
	// Keep consuming repeats and the matching keyup after the panel closes.
	consume, trigger := a.escapeShortcut.handle(event, a.ui.visible && activeModifiers() == 0)
	if trigger {
		postMessage.Call(a.hwnd, wmDismiss, a.generation, vkEscape)
	}
	return consume
}

const (
	vkAlt  = 0x12
	vkLAlt = 0xa4
	vkRAlt = 0xa5
)

// The low-level hook runs before Windows updates this key's state. On release
// only the opposite Alt can still be down. Never consume either key.
func inspectAlt(event *keyboardEvent) (uintptr, bool) {
	const injected, keyUp = 0x10, 0x80
	if event.flags&injected != 0 || (event.vk != vkLAlt && event.vk != vkRAlt && event.vk != vkAlt) {
		return 0, false
	}
	if event.flags&keyUp == 0 || event.vk == vkLAlt && pressed(vkRAlt) || event.vk == vkRAlt && pressed(vkLAlt) {
		return 1, true
	}
	return 0, true
}

// WH_KEYBOARD_LL runs on our message thread. Keep clipboard and rendering
// work out of the callback, and never send the shortcut key back to the game.
func onShortcut(code int32, msg uintptr, event *keyboardEvent) uintptr {
	a := &app
	if code == 0 && a.keyHook != 0 && a.game != 0 {
		if a.ui.visible && a.ui.search.Item.Base != "" {
			if held, ok := inspectAlt(event); ok {
				postMessage.Call(a.hwnd, wmInspect, a.generation, held)
			}
		}
		if a.queuedShortcut.Key != 0 && event.flags&0x90 == 0 && event.vk != a.queuedShortcut.Key {
			a.clearQueuedShortcut()
		}
		if event.vk == vkEscape && foreground() == a.game && a.consumeEscape(event) {
			return 1
		}
		if s := a.shortcutFor(event.vk); s != nil && foreground() == a.game {
			var command string
			var mods uint8
			var match bool
			if !s.held && event.flags&0x90 == 0 {
				mods = activeModifiers()
				command, match = a.shortcutAction(event.vk, mods)
				// Keep logging and tray notifications out of the low-level hook.
				if reason := a.hideoutSkipReason(event.vk, mods, match); reason != 0 {
					postMessage.Call(a.hwnd, wmHideoutSkipped, a.keyHook, uintptr(reason))
				}
			}
			consume, trigger := s.handle(event, match)
			keys := chord{event.vk, mods}
			if trigger && a.queuedShortcut.Key == 0 && (!a.pending || keys == a.shortcuts().Regex) {
				if ok, _, _ := postMessage.Call(a.hwnd, wmShortcut, a.keyHook, uintptr(event.vk)); ok != 0 {
					a.queuedShortcut = keys
					a.queuedCommand = command
				}
			}
			if consume {
				return 1
			}
		}
		// Only keys that reached PoE can edit a draft.
		chatKey := event.vk == vkEnter || event.vk == vkEscape
		if (chatKey || a.chat == chatOpened || a.chat == chatUncertain) && foreground() == a.game {
			a.observeChatKey(event, chatKey && pressed(uintptr(event.vk)))
		}
	}
	result, _, _ := nextHook.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(event)))
	return result
}

func (a *application) dispatchShortcut(hook uintptr, key uint32) {
	if hook == 0 || hook != a.keyHook || key == 0 || key != a.queuedShortcut.Key {
		return
	}
	a.recordClient(clientCheck{a.lastClient.exe, clientReceived})
	// Both actions may share the same physical key with different modifiers.
	if a.queuedShortcut == a.shortcuts().Regex {
		a.clearQueuedShortcut()
		a.toggleStash()
		return
	}
	a.runQueuedShortcut()
}

func (a *application) unbind() {
	if a.keyHook != 0 {
		removeHook.Call(a.keyHook)
		a.keyHook = 0
	}
	a.clearQueuedShortcut()
	a.customKeys, a.customActions = nil, nil
	a.shortcut = keyShortcut{}
	a.instaShortcut = keyShortcut{}
	a.stashShortcut = keyShortcut{}
	a.boundShortcut = keyShortcut{}
	a.escapeShortcut = keyShortcut{}
	a.commandShortcuts = [len(chatCommands)]keyShortcut{}
}

func installInputHook(kind, callback uintptr) (uintptr, error) {
	var module windows.Handle
	if err := windows.GetModuleHandleEx(2, nil, &module); err != nil {
		return 0, err
	}
	hook, _, err := setWindowsHook.Call(kind, callback, uintptr(module), 0)
	if hook == 0 {
		return 0, err
	}
	return hook, nil
}

func (a *application) bindOverlayKeys() {
	keys := a.shortcuts()
	a.shortcut = keyShortcut{key: keys.Price.Key, held: keys.Price.Key != 0 && pressed(uintptr(keys.Price.Key))}
	a.instaShortcut = keyShortcut{key: keys.Insta.Key, held: keys.Insta.Key != 0 && pressed(uintptr(keys.Insta.Key))}
	a.stashShortcut = keyShortcut{key: keys.Regex.Key, held: keys.Regex.Key != 0 && pressed(uintptr(keys.Regex.Key))}
	a.boundShortcut = keyShortcut{key: keys.Bound.Key, held: keys.Bound.Key != 0 && pressed(uintptr(keys.Bound.Key))}
}

func (a *application) bindShortcut() error {
	const whKeyboardLL = 13
	a.bindOverlayKeys()
	a.escapeShortcut = keyShortcut{key: vkEscape, held: pressed(vkEscape)}
	a.bindCommands()
	hook, err := installInputHook(whKeyboardLL, windows.NewCallback(onShortcut))
	if err != nil {
		return err
	}
	a.keyHook = hook
	return nil
}

func (a *application) focusChanged() {
	a.updateFocus(foreground(), false)
}

func (a *application) updateFocus(h uintptr, confirmed bool) {
	a.observeChatFocus(h)
	if a.blurPending {
		killTimer.Call(a.hwnd, timerBlur)
		a.blurPending = false
	}
	if h != a.game {
		a.cancelCopy()
		a.unbind()
		a.game = 0
	}
	if h == a.hwnd || a.pins[h] != nil || a.keyHook != 0 {
		return
	}
	client := inspectClient(h, true)
	if client.state != clientRecognized {
		if a.recordClient(client) && client.state == clientElevated {
			title, body := a.adminWarning()
			a.notify(title, body, 2, a.showAdminHelp) // NIIF_WARNING
		}
		// During activation GetForegroundWindow can briefly be NULL. Release
		// shortcuts immediately, but confirm focus loss before hiding the UI.
		// Explicit outside clicks and the close button still dismiss immediately.
		if !confirmed && (a.ui.visible || len(a.pins) != 0) {
			if id, _, _ := setTimer.Call(a.hwnd, timerBlur, 160, 0); id != 0 {
				a.blurPending = true
				return
			}
		}
		if a.ui.visible {
			slog.Info("panel dismissed", "reason", "focus left game")
		}
		a.hide()
		for hwnd := range a.pins {
			showWindow.Call(hwnd, 0)
		}
		return
	}
	a.game = h
	a.resumeChat(h)
	if a.ui.visible && a.ui.search.Item.Base != "" {
		a.setAltHidden(pressed(vkAlt))
	}
	for hwnd := range a.pins {
		showWindow.Call(hwnd, 8) // SW_SHOWNA
	}
	a.priceTooltip()
	client.state = clientReady
	if err := a.bindShortcut(); err != nil {
		client.state = clientHookFailed
		slog.Warn("hotkey unavailable", "error", err)
		a.tooltip(a.language().Text("Hotkeys unavailable", "Горячие клавиши недоступны"))
		a.showError(a.language().Text("Hotkey unavailable • Check game privileges", "Проверь права игры и доступность сочетания клавиш"))
	}
	a.recordClient(client)
	trayIcon.Call(1, uintptr(unsafe.Pointer(&a.tray)))
}

func (a *application) cancelCopy() {
	if !a.pending {
		return
	}
	a.pending, a.instantCopy = false, false
	a.copyDeadline = time.Time{}
	killTimer.Call(a.hwnd, timerCopy)
	clipboardUnwatch.Call(a.hwnd)
}

func pressed(key uintptr) bool { v, _, _ := keyState.Call(key); return v&0x8000 != 0 }

// Release only a Ctrl key we injected ourselves.
func copyInput(mods uint8) []keyInput {
	switch mods {
	case modCtrl:
		return []keyInput{{kind: 1, vk: 'C'}, {kind: 1, vk: 'C', flags: 2}}
	case 0:
		return []keyInput{{kind: 1, vk: 0x11}, {kind: 1, vk: 'C'}, {kind: 1, vk: 'C', flags: 2}, {kind: 1, vk: 0x11, flags: 2}}
	}
	return nil
}

func (a *application) copyItem(instant bool) {
	if a.pending || a.keyHook == 0 || a.game == 0 || foreground() != a.game || !isGame(a.game) {
		return
	}
	mods := activeModifiers()
	keys := copyInput(mods)
	if len(keys) == 0 {
		return
	}
	a.hide()
	if ok, _, _ := clipboardWatch.Call(a.hwnd); ok == 0 {
		a.showError(a.language().Text("Clipboard notifications unavailable", "Нет уведомлений об изменении буфера обмена"))
		return
	}
	a.pending, a.instantCopy = true, instant
	a.copyOrigin = cursor()
	a.sequence, _, _ = clipboardSeq.Call()
	// WM_CLIPBOARDUPDATE is the fast path. Retry a busy clipboard on the
	// message thread without blocking the hooks or sending another Ctrl+C.
	a.copyDeadline = time.Now().Add(850 * time.Millisecond)
	if t, _, _ := setTimer.Call(a.hwnd, timerCopy, 25, 0); t == 0 {
		a.cancelCopy()
		a.showError(a.language().Text("Copy timer unavailable", "Не удалось запустить таймер копирования"))
		return
	}
	if foreground() != a.game || activeModifiers() != mods {
		a.cancelCopy()
		return
	}
	n := uintptr(len(keys))
	if sent, _, _ := sendInput.Call(n, uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0])); sent != n {
		a.cancelCopy()
		a.recordClient(clientCheck{a.lastClient.exe, clientBlocked})
		a.showError(a.language().Text("Copy blocked • Check game privileges", "Копирование заблокировано. Проверь права игры"))
	}
}

func (a *application) received() {
	if !a.pending {
		return
	}
	game := a.game
	if game == 0 || foreground() != game {
		a.cancelCopy()
		return
	}
	seq, _, _ := clipboardSeq.Call()
	var text string
	var err error
	if seq == a.sequence || seq == 0 {
		err = errNoCopy
	} else {
		text, err = readClipboard(a.hwnd, seq, 131074, a.language())
	}
	if !a.pending || a.game != game {
		return
	}
	if retryClipboard(err, time.Now(), a.copyDeadline) {
		return
	}
	instant := a.instantCopy
	a.cancelCopy()
	if foreground() != game || !isGame(game) {
		return
	}
	if err != nil {
		slog.Warn("item clipboard", "reason", err)
		a.showError(clipboardMessage(err, a.language()))
		return
	}
	a.present(text)
	if instant {
		a.beginPrice()
	}
}

var (
	errNoCopy           = errors.New("no clipboard update")
	errClipboardBusy    = errors.New("clipboard busy")
	errClipboardChanged = errors.New("clipboard changed")
)

func retryClipboard(err error, now, deadline time.Time) bool {
	return now.Before(deadline) && (err == errNoCopy || err == errClipboardBusy || err == errClipboardChanged)
}

func clipboardMessage(err error, lang item.Language) string {
	switch err {
	case errNoCopy:
		return lang.Text("No item copied • Hover an item and retry", "Наведи курсор на предмет и повтори попытку")
	case errClipboardBusy:
		return lang.Text("Clipboard busy • Retry", "Буфер обмена занят. Повтори попытку")
	case errClipboardChanged:
		return lang.Text("Clipboard changed again • Retry", "Буфер обмена изменился. Повтори попытку")
	}
	return err.Error()
}

// A clipboard owner may be NULL or a clipboard manager. Check freshness
// under the clipboard lock and let the item parser validate the payload.
func readClipboard(h, sequence, limit uintptr, lang item.Language) (string, error) {
	if ok, _, _ := openClipboard.Call(h); ok == 0 {
		return "", errClipboardBusy
	}
	defer closeClipboard.Call()
	if current, _, _ := clipboardSeq.Call(); current != sequence {
		return "", errClipboardChanged
	}
	mem, _, _ := clipboardData.Call(13) // CF_UNICODETEXT
	if mem == 0 {
		return "", errors.New(lang.Text("No Unicode item text", "В буфере обмена нет текста"))
	}
	return unicodeText(mem, limit, lang)
}

func unicodeText(mem, limit uintptr, lang item.Language) (string, error) {
	size, _, _ := globalSize.Call(mem)
	if size < 2 || size > limit {
		return "", errors.New(lang.Text("Invalid item size", "Недопустимый размер текста"))
	}
	p, _, _ := globalLock.Call(mem)
	if p == 0 {
		return "", errors.New(lang.Text("Unable to read item", "Не удалось прочитать буфер обмена"))
	}
	defer globalUnlock.Call(mem)
	buf := make([]uint16, size/2)
	moveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), p, uintptr(len(buf)*2))
	return windows.UTF16ToString(buf), nil
}
