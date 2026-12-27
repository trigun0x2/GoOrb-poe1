package desktop

import (
	"log/slog"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func (a *application) startEdit(field *string, x, y int, fallback string) {
	u := &a.ui
	value := *field
	if value == "" {
		value = fallback
	}
	setForeground.Call(a.hwnd)
	w, height := fieldWidth, fieldHeight
	if u.exchange != "" {
		w, height = exchangeFieldWidth, 28
	}
	edit, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("EDIT"))), uintptr(unsafe.Pointer(wide(value))), 0x50800081, uintptr(u.mainInset()+u.px(x)), uintptr(u.px(y)), uintptr(u.px(w)), uintptr(u.px(height)), a.hwnd, 0, 0, 0)
	if edit == 0 {
		slog.Error("create edit", "error", err)
		return
	}
	u.edit, u.field = edit, field
	u.wheelDelta = 0
	sendMessage.Call(edit, 0x30, u.fonts[3], 1)
	sendMessage.Call(edit, 0xc5, 12, 0)
	setFocus.Call(edit)
	sendMessage.Call(edit, 0xb1, 0, ^uintptr(0))
}
func (a *application) textField(value string, y int, limit uintptr) uintptr {
	return a.ui.editField(a.hwnd, width, value, y, 23, limit, 0x50000080)
}

func (u *canvas) editField(parent uintptr, fieldWidth int, value string, y, height int, limit, style uintptr) uintptr {
	h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(wide("EDIT"))), uintptr(unsafe.Pointer(wide(value))),
		style, 0, 0, 0, 0, parent, 0, 0, 0)
	if h != 0 {
		u.placeEdit(h, fieldWidth, y, height)
		sendMessage.Call(h, 0xc5, limit, 0)
	}
	return h
}

func (u *canvas) placeEdit(h uintptr, fieldWidth, y, height int) {
	if h == 0 {
		return
	}
	sendMessage.Call(h, wmSetFont, u.fonts[0], 0)
	setWindowPos.Call(h, 0, uintptr(u.px(margin+9)), uintptr(u.px(y)), uintptr(u.px(fieldWidth-2*margin-18)), uintptr(u.px(height)), swpKeepFocus)
	invalidate.Call(h, 0, 1)
}

// selectAll adds Ctrl+A, which the classic EDIT control lacks. AltGr reports
// Ctrl+Alt, so requiring Ctrl alone keeps characters such as ą and @ typable.
func selectAll(h, key uintptr, mods uint8) bool {
	if key != 'A' || mods != modCtrl {
		return false
	}
	var name [8]uint16
	n, err := windows.GetClassName(windows.HWND(h), &name[0], int32(len(name)))
	if err != nil || !strings.EqualFold(windows.UTF16ToString(name[:n]), "EDIT") {
		return false
	}
	sendMessage.Call(h, 0xb1, 0, ^uintptr(0)) // EM_SETSEL
	return true
}

func editorText(h uintptr) string {
	var b [4097]uint16
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return windows.UTF16ToString(b[:])
}

func (u *overlay) boundText() string {
	return strings.ReplaceAll(strings.TrimSpace(editorText(u.edit)), ",", ".")
}

func (u *overlay) finishEdit(commit bool) {
	if u.edit == 0 {
		return
	}
	edit := u.edit
	if commit {
		if u.exchange == "" {
			*u.field = u.boundText()
			if u.exactPeer != nil {
				*u.exactPeer = *u.field
			}
		} else {
			*u.field = editorText(edit)
		}
	}
	u.edit = 0
	if u.wheelField == u.field {
		u.wheelField = nil
	}
	u.field, u.exactPeer = nil, nil
	destroyWindow.Call(edit)
}

// Keep unfinished input attached to its row. Scrolling it out of view cancels the draft.
func (u *overlay) alignBoundEditor() {
	for _, line := range u.lines {
		if line.index == mapHeader {
			continue
		}
		r := &u.search.Rows[line.index]
		x := fieldMin
		if u.field == &r.Max {
			x = fieldMax
		} else if u.field != &r.Min {
			continue
		}
		setWindowPos.Call(u.edit, 0, uintptr(u.mainInset()+u.px(x)), uintptr(u.px(line.top+fieldY)), uintptr(u.px(fieldWidth)), uintptr(u.px(fieldHeight)), swpKeepFocus)
		return
	}
	u.finishEdit(false)
}
