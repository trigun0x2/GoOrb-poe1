package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/ward-sentry/GoOrb/internal/localfile"
)

const (
	modCtrl uint8 = 1 << iota
	modShift
	modAlt
	modWin
)

type chord struct {
	Key  uint32 `json:"key"`
	Mods uint8  `json:"mods"`
}

type commandBinding struct {
	chord
	Command string `json:"command"`
}

func activeModifiers() uint8 {
	var mods uint8
	if pressed(0x11) {
		mods |= modCtrl
	}
	if pressed(0x10) {
		mods |= modShift
	}
	if pressed(0x12) {
		mods |= modAlt
	}
	if pressed(0x5b) || pressed(0x5c) {
		mods |= modWin
	}
	return mods
}

func (c chord) String() string {
	var label string
	if c.Mods&modCtrl != 0 {
		label += "Ctrl+"
	}
	if c.Mods&modShift != 0 {
		label += "Shift+"
	}
	if c.Mods&modAlt != 0 {
		label += "Alt+"
	}
	switch k := c.Key; {
	case k >= vkF1 && k < vkF1+12:
		return label + fmt.Sprintf("F%d", k-vkF1+1)
	case k >= 0x60 && k <= 0x69:
		return label + fmt.Sprintf("Num %d", k-0x60)
	case k >= 'A' && k <= 'Z' || k >= '0' && k <= '9':
		return label + string(rune(k))
	}
	return ""
}

func validCommand(s string) bool {
	return len(s) > 1 && s[0] == '/' && s[1] != '/' && strings.TrimSpace(s[1:]) == s[1:] &&
		!strings.ContainsFunc(s, unicode.IsControl) && !strings.ContainsAny(s, "\u2028\u2029") &&
		len(utf16.Encode([]rune(s))) <= 255
}

func (a *application) chordError(c chord, index int) string {
	tr := a.language().Text
	if c.String() == "" || c.Mods & ^(modCtrl|modShift|modAlt) != 0 {
		return tr("Choose A–Z, 0–9, Num 0–9 or F1–F12", "Выбери A–Z, 0–9, Num 0–9 или F1–F12")
	}
	if c.Mods == modCtrl && (c.Key == 'C' || len(a.cfg.Hotkey) == 6 && c.Key == uint32(a.cfg.Hotkey[5])) ||
		c.Mods&modAlt != 0 && c.Key == vkF1+3 {
		return tr("This shortcut is reserved", "Это сочетание зарезервировано")
	}
	used := tr("This shortcut is already in use", "Это сочетание уже занято")
	if c.Mods == 0 && c.Key >= vkF1 && !a.commands.available(-1, uint8(c.Key-vkF1+1)) {
		return used
	}
	for i, b := range a.custom {
		if i != index && b.chord == c {
			return used
		}
	}
	return ""
}

func (a *application) bindingPath() string {
	return filepath.Join(a.configDir, "bindings.json")
}

func (a *application) loadBindings() {
	a.custom, a.customInvalid = nil, false
	data, err := os.ReadFile(a.bindingPath())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var list []commandBinding
	if err != nil || json.Unmarshal(data, &list) != nil || list == nil {
		a.customInvalid = true
		return
	}
	for _, b := range list {
		if !validCommand(b.Command) || a.chordError(b.chord, -1) != "" {
			a.custom, a.customInvalid = nil, true
			return
		}
		a.custom = append(a.custom, b)
	}
}

func (a *application) clearQueuedCommand() {
	if !a.commandDeadline.IsZero() {
		killTimer.Call(a.hwnd, timerCommand)
		a.commandDeadline = time.Time{}
	}
	a.queuedCommand, a.queuedKey = "", 0
}

// Wait for physical modifiers to be released so Enter opens normal chat.
// Never synthesize a release or submit a delayed command after focus loss.
func (a *application) runQueuedCommand() {
	cmd := a.queuedCommand
	if cmd == "" || a.game == 0 || a.keyHook == 0 || a.pending || a.demo || a.chatLikelyOpen ||
		foreground() != a.game || !a.commandDeadline.IsZero() && time.Now().After(a.commandDeadline) {
		a.clearQueuedCommand()
		return
	}
	if activeModifiers() != 0 {
		if a.commandDeadline.IsZero() {
			a.commandDeadline = time.Now().Add(1500 * time.Millisecond)
			if id, _, _ := setTimer.Call(a.hwnd, timerCommand, 25, 0); id == 0 {
				a.clearQueuedCommand()
			}
		}
		return
	}
	a.clearQueuedCommand()
	a.sendCommand(cmd)
}

const (
	bindingHeight  = 338
	bindingKeysY   = 191
	bindingButtons = 286
)

type bindingEditor struct {
	field                    uintptr
	index                    int
	keys                     chord
	recording, confirmDelete bool
	err                      string
}

func (a *application) openBinding(index int) {
	if a.customInvalid || index < -1 || index >= len(a.custom) {
		return
	}
	a.hide()
	u := &a.ui
	e := &bindingEditor{index: index}
	value := ""
	if index >= 0 {
		b := a.custom[index]
		value, e.keys = b.Command, b.chord
	}
	u.binding = e
	a.generation++
	a.showPanel(cursor())
	if !u.visible {
		return
	}
	setForeground.Call(a.hwnd)
	e.field = a.textField(value, 120, 255)
	if e.field == 0 {
		a.showError(a.language().Text("Editor unavailable", "Не удалось открыть редактор"))
		return
	}
	setFocus.Call(e.field)
	end := uintptr(len(utf16.Encode([]rune(value))))
	sendMessage.Call(e.field, 0xb1, end, end)
}

func (a *application) saveBinding(remove bool) {
	e := a.ui.binding
	if e == nil || a.customInvalid || e.field == 0 {
		return
	}
	defer a.redraw()
	next := slices.Clone(a.custom)
	tr := a.language().Text
	if remove {
		if e.index < 0 {
			return
		}
		if !e.confirmDelete {
			e.confirmDelete = true
			return
		}
		next = slices.Delete(next, e.index, e.index+1)
	} else {
		cmd := strings.TrimSpace(editorText(e.field))
		if !validCommand(cmd) {
			e.err = tr("Enter a single command starting with /", "Введи одну команду, начиная с /")
			return
		}
		if e.err = a.chordError(e.keys, e.index); e.err != "" {
			return
		}
		b := commandBinding{e.keys, cmd}
		if e.index < 0 {
			next = append(next, b)
		} else {
			next[e.index] = b
		}
	}
	if err := localfile.WriteJSON(a.bindingPath(), next); err != nil {
		e.err = tr("Could not save bindings.json", "Не удалось сохранить bindings.json")
		return
	}
	a.custom = next
	if a.keyHook != 0 {
		a.clearQueuedCommand()
		a.bindCommands()
	}
	a.hide()
}

func (a *application) recordBinding(on bool) {
	e := a.ui.binding
	e.recording, e.confirmDelete, e.err = on, false, ""
	if on {
		setFocus.Call(a.hwnd)
	} else {
		setFocus.Call(e.field)
	}
	a.redraw()
}

func (a *application) bindingKey(h uintptr, key uint32) bool {
	e := a.ui.binding
	if h != a.hwnd && h != e.field {
		return false
	}
	if key == 27 {
		if e.recording {
			a.recordBinding(false)
		} else {
			a.hide()
		}
		return true
	}
	if key == 9 {
		a.recordBinding(!e.recording)
		return true
	}
	if e.recording {
		switch key {
		case 0x10, 0x11, 0x12, 0x5b, 0x5c:
			return true
		}
		c := chord{key, activeModifiers()}
		if e.err = a.chordError(c, e.index); e.err == "" {
			e.keys, e.recording = c, false
		}
		a.redraw()
		return true
	}
	if key == 13 {
		a.saveBinding(false)
		return true
	}
	return false
}

func (a *application) clickBinding(x, y int) {
	e := a.ui.binding
	if x < margin || x >= width-margin {
		return
	}
	if y >= 113 && y < 149 {
		a.recordBinding(false)
		return
	}
	if y >= bindingKeysY && y < bindingKeysY+38 {
		a.recordBinding(!e.recording)
		return
	}
	if y < bindingButtons || y >= bindingButtons+34 {
		return
	}
	switch {
	case x >= stashAction:
		if !e.recording {
			a.saveBinding(false)
		}
	case x >= stashAction-110 && x < stashAction-10:
		a.hide()
	case x < margin+136 && e.index >= 0:
		a.saveBinding(true)
	}
}

func (a *application) drawBinding() {
	u := &a.ui
	e := u.binding
	tr := a.language().Text
	w := width - 2*margin
	title := tr("New chat command", "Новая команда чата")
	if e.index >= 0 {
		title = tr("Edit chat command", "Изменить команду чата")
	}
	u.text(margin, 43, w, 32, 1, gold, title, false)
	u.text(margin, 89, w, 20, 3, dim, tr("Command  ·  e.g. /help", "Команда  ·  например /help"), false)
	u.rounded(margin, 113, w, 36, lineColor)
	u.rounded(margin+1, 114, w-2, 34, panel)
	u.text(margin, 167, w, 20, 3, dim, tr("Shortcut", "Сочетание клавиш"), false)
	label := e.keys.String()
	if label == "" {
		label = tr("Click to set shortcut", "Нажми для записи сочетания")
	}
	bg, fg := uintptr(panel), uintptr(mint)
	if e.recording {
		label = tr("Press keys now  ·  Esc to cancel", "Нажми клавиши  ·  Esc для отмены")
		bg, fg = selected, white
	}
	u.rounded(margin, bindingKeysY, w, 38, bg)
	u.text(margin, bindingKeysY, w, 38, 3, fg, label, true)
	hint, tint := "A–Z, 0–9, Num 0–9, F1–F12   ·   Ctrl, Shift, Alt", uintptr(dim)
	if e.err != "" {
		hint, tint = e.err, red
	}
	u.text(margin, 238, w, 28, 5, tint, hint, false)
	button := func(x, w int, label string, bg, fg uintptr) {
		u.rounded(x, bindingButtons, w, 34, bg)
		u.text(x, bindingButtons, w, 34, 3, fg, label, true)
	}
	if e.index >= 0 {
		label := tr("Delete", "Удалить")
		if e.confirmDelete {
			label = tr("Delete now?", "Точно удалить?")
		}
		button(margin, 136, label, panel, red)
	}
	button(stashAction-110, 100, tr("Cancel", "Отмена"), panel, white)
	bg, fg = mint, dark
	if e.recording {
		bg, fg = panel, dim
	}
	button(stashAction, 134, tr("Save", "Сохранить"), bg, fg)
}
