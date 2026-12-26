package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unsafe"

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

// Nonnegative editor indices refer to saved chat commands. -1 creates a command.
const (
	bindPrice = -2
	bindRegex = -3
	bindInsta = -4
	bindBound = -5
)

type overlayHotkeys struct {
	Price chord `json:"priceCheck"`
	Regex chord `json:"regex"`
	Insta chord `json:"instaPriceCheck,omitzero"`
	Bound chord `json:"boundRegex,omitzero"`
}

func (k overlayHotkeys) priceCheck(c chord) bool {
	return c.Key != 0 && (c == k.Price || c == k.Insta)
}

func (k overlayHotkeys) boundRegex(c chord) bool {
	return c.Key != 0 && c == k.Bound
}

func (k *overlayHotkeys) binding(index int) *chord {
	switch index {
	case bindPrice:
		return &k.Price
	case bindInsta:
		return &k.Insta
	case bindRegex:
		return &k.Regex
	case bindBound:
		return &k.Bound
	}
	return nil
}

func (k overlayHotkeys) priceHint() string {
	if k.Price.Key != 0 {
		return k.Price.String()
	}
	return k.Insta.String()
}

func (k overlayHotkeys) canUnbind(index int) bool {
	c := k.binding(index)
	return c != nil && c.Key != 0
}

func (a *application) shortcuts() overlayHotkeys {
	if a.hotkeys != nil {
		return *a.hotkeys
	}
	// Older installations store a validated Ctrl+letter in config.json.
	price := chord{'D', modCtrl}
	if len(a.cfg.Hotkey) == 6 {
		price.Key = uint32(a.cfg.Hotkey[5])
	}
	return overlayHotkeys{Price: price, Regex: chord{0x20, modShift}}
}

func (a *application) hotkeyPath() string {
	return filepath.Join(a.configDir, "hotkeys.json")
}

func (a *application) loadHotkeys() {
	a.hotkeys = nil
	data, err := os.ReadFile(a.hotkeyPath())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	// Older files omit Insta and Bound. Explicit zero chords mean unbound, even for all four.
	var saved struct {
		Price *chord `json:"priceCheck"`
		Regex *chord `json:"regex"`
		Insta chord  `json:"instaPriceCheck"`
		Bound chord  `json:"boundRegex"`
	}
	if err == nil && json.Unmarshal(data, &saved) == nil && saved.Price != nil && saved.Regex != nil {
		a.hotkeys = &overlayHotkeys{Price: *saved.Price, Regex: *saved.Regex, Insta: saved.Insta, Bound: saved.Bound}
		valid := func(c chord, index int) bool {
			return c == (chord{}) || a.chordError(c, index) == ""
		}
		if valid(*saved.Price, bindPrice) && valid(*saved.Regex, bindRegex) && valid(saved.Insta, bindInsta) && valid(saved.Bound, bindBound) {
			return
		}
	}
	a.hotkeys = nil
	slog.Warn("cannot load hotkeys.json, using default shortcuts")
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

// Left and right variants, so exactly the held keys can be restored. Alt comes
// first because its release must be masked by a Ctrl tap.
func heldModifiers() []uint16 {
	var held []uint16
	for _, vk := range []uint16{vkLAlt, vkRAlt, 0xa2, 0xa3, 0xa0, 0xa1} {
		if pressed(uintptr(vk)) {
			held = append(held, vk)
		}
	}
	return held
}

// Lift the held modifiers, enter the keys and press the modifiers again, all in
// one batch. Physical events wait for our hook, so none can be left stuck.
func liftModifiers(held []uint16, keys []keyInput) []keyInput {
	if len(held) == 0 {
		return keys
	}
	const extended, keyUp = 1, 2
	event := func(vk uint16, flags uint32) keyInput {
		if vk == 0xa3 || vk == vkRAlt {
			flags |= extended
		}
		return keyInput{kind: 1, vk: vk, flags: flags}
	}
	// Alt released on its own would activate the window menu.
	out := []keyInput{event(0x11, 0)}
	for _, vk := range held {
		out = append(out, event(vk, keyUp))
	}
	out = append(append(out, event(0x11, keyUp)), keys...)
	for i, vk := range held {
		out = append(out, event(vk, 0))
		alt := vk == vkLAlt || vk == vkRAlt
		if alt && (i+1 == len(held) || held[i+1] != vkRAlt) {
			out = append(out, event(0x11, 0), event(0x11, keyUp))
		}
	}
	return out
}

// Send everything together. Returns false if Windows blocked the input.
func sendKeys(keys []keyInput) bool {
	n := uintptr(len(keys))
	sent, _, err := sendInput.Call(n, uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0]))
	if sent != n {
		slog.Warn("keyboard input blocked", "sent", sent, "error", err)
	}
	return sent == n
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
	case k == 0x20:
		return label + "Space"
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
	if c.String() == "" || c.Mods & ^(modCtrl|modShift|modAlt) != 0 || c.Key == 0x20 && c.Mods == 0 {
		return tr("Use a letter, digit, F1–F12 or modified Space", "Выбери букву, цифру, F1–F12 или пробел с модификатором")
	}
	if c.Mods == modCtrl && c.Key == 'C' || c.Mods&modAlt != 0 && (c.Key == vkF1+3 || c.Key == 0x20) {
		return tr("This shortcut is reserved", "Это сочетание зарезервировано")
	}
	used := tr("This shortcut is already in use", "Это сочетание уже занято")
	keys := a.shortcuts()
	if index != bindPrice && c == keys.Price || index != bindRegex && c == keys.Regex || index != bindInsta && c == keys.Insta || index != bindBound && c == keys.Bound {
		return used
	}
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

func (a *application) clearQueuedShortcut() {
	a.queuedCommand, a.queuedShortcut = "", chord{}
}

// Act on the key press. Input helpers lift modifiers that are still held.
func (a *application) runQueuedShortcut() {
	cmd, c := a.queuedCommand, a.queuedShortcut
	a.clearQueuedShortcut()
	keys := a.shortcuts()
	price := keys.priceCheck(c)
	blockedByChat := a.chat.guarded() && (!price || c.Mods != modCtrl)
	if blockedByChat || a.game == 0 || a.keyHook == 0 || a.pending || a.demo || foreground() != a.game {
		return
	}
	switch {
	case price:
		a.copyItem(c == keys.Insta)
	case keys.boundRegex(c):
		a.pasteBoundRegex()
	case cmd != "":
		a.sendCommand(cmd)
	}
}

const (
	commandFieldY  = 120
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
	if index < bindBound || index >= len(a.custom) || a.customInvalid && index >= -1 {
		return
	}
	s := &a.settings
	e := &bindingEditor{index: index}
	value := ""
	switch {
	case index < -1:
		keys := a.shortcuts()
		e.keys = *keys.binding(index)
	case index >= 0:
		b := a.custom[index]
		value, e.keys = b.Command, b.chord
	}
	e.recording = index < -1
	s.binding = e
	s.redraw()
	if e.recording {
		setFocus.Call(a.settings.hwnd)
		return
	}
	e.field = s.canvas.editField(s.hwnd, settingsWidth, value, commandFieldY, 23, 255, 0x50000080)
	if e.field == 0 {
		s.closeEditor()
		showMessage("GoOrb", a.language().Text("Editor unavailable", "Не удалось открыть редактор"), 0x30)
		return
	}
	setFocus.Call(e.field)
	end := uintptr(len(utf16.Encode([]rune(value))))
	sendMessage.Call(e.field, 0xb1, end, end)
}

func (a *application) saveBinding(remove bool) {
	e := a.settings.binding
	if e == nil || e.recording && (!remove || !a.shortcuts().canUnbind(e.index)) {
		return
	}
	defer a.settings.redraw()
	tr := a.language().Text
	if e.index < -1 {
		keys := a.shortcuts()
		if remove && keys.canUnbind(e.index) {
			*keys.binding(e.index) = chord{}
		} else if e.err = a.chordError(e.keys, e.index); e.err != "" {
			return
		} else {
			*keys.binding(e.index) = e.keys
		}
		if err := localfile.WriteJSON(a.hotkeyPath(), keys); err != nil {
			e.err = tr("Could not save hotkeys.json", "Не удалось сохранить hotkeys.json")
			return
		}
		a.hotkeys = &keys
		if a.keyHook != 0 {
			a.clearQueuedShortcut()
			a.bindOverlayKeys()
		}
		a.settings.redraw()
		a.priceTooltip()
		trayIcon.Call(1, uintptr(unsafe.Pointer(&a.tray)))
		a.settings.closeEditor()
		return
	}
	if a.customInvalid || e.field == 0 {
		return
	}
	next := slices.Clone(a.custom)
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
	if d := a.settings.list; d != nil && d.id == settingChat {
		index := d.index
		if e.index == -1 {
			index = len(chatCommands) + len(next)
		}
		a.showCommands(index)
	}
	if a.keyHook != 0 {
		a.clearQueuedShortcut()
		a.bindCommands()
	}
	a.settings.closeEditor()
}

func (a *application) recordBinding(on bool) {
	e := a.settings.binding
	e.recording, e.confirmDelete, e.err = on, false, ""
	if on || e.field == 0 {
		setFocus.Call(a.settings.hwnd)
	} else {
		setFocus.Call(e.field)
	}
	a.settings.redraw()
}

func (a *application) bindingKey(h uintptr, key uint32) bool {
	e := a.settings.binding
	if h != a.settings.hwnd && h != e.field {
		return false
	}
	if key == vkEscape {
		if e.recording {
			a.recordBinding(false)
		} else {
			a.settings.closeEditor()
		}
		return true
	}
	if key == vkTab {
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
		a.settings.redraw()
		return true
	}
	if key == vkEnter {
		a.saveBinding(false)
		return true
	}
	return false
}

func (a *application) clickBinding(x, y int) {
	e := a.settings.binding
	if x < margin || x >= settingsWidth-margin {
		return
	}
	if e.field != 0 && y >= 113 && y < 149 {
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
	case x >= settingsAction:
		if !e.recording {
			a.saveBinding(false)
		}
	case x >= settingsAction-110 && x < settingsAction-10:
		a.settings.closeEditor()
	case x < margin+136 && (e.index >= 0 || a.shortcuts().canUnbind(e.index)):
		a.saveBinding(true)
	}
}

func (a *application) drawBinding() {
	u := &a.settings.canvas
	e := a.settings.binding
	tr := a.language().Text
	w := settingsWidth - 2*margin
	title := tr("New chat command", "Новая команда чата")
	if e.index == bindPrice {
		title = tr("Price check", "Проверка цены")
	} else if e.index == bindInsta {
		title = tr("Insta price check", "Мгновенная проверка цены")
	} else if e.index == bindRegex {
		title = "Regex"
	} else if e.index == bindBound {
		title = tr("Paste bound regex", "Вставка выбранного regex")
	} else if e.index >= 0 {
		title = tr("Edit chat command", "Изменить команду чата")
	}
	u.text(margin, 43, w, 32, 1, gold, title, false)
	if e.index < -1 {
		keys := a.shortcuts()
		current := keys.binding(e.index).String()
		if current == "" {
			current = tr("Not assigned", "Не назначено")
		}
		u.text(margin, 89, w, 20, 3, dim, tr("Current shortcut", "Текущие клавиши"), false)
		u.text(margin, 113, w, 36, 1, white, current, false)
	} else {
		u.text(margin, 89, w, 20, 3, dim, tr("Command  ·  e.g. /help", "Команда  ·  например /help"), false)
		u.rounded(margin, 113, w, 36, lineColor)
		u.rounded(margin+1, 114, w-2, 34, panel)
	}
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
	hint, tint := "A–Z, 0–9, Num 0–9, F1–F12, Space   ·   Ctrl, Shift, Alt", uintptr(dim)
	if e.err != "" {
		hint, tint = e.err, red
	}
	u.text(margin, 238, w, 28, 5, tint, hint, false)
	button := func(x, w int, label string, bg, fg uintptr) {
		u.rounded(x, bindingButtons, w, 34, bg)
		u.text(x, bindingButtons, w, 34, 3, fg, label, true)
	}
	if a.shortcuts().canUnbind(e.index) {
		button(margin, 136, tr("Unbind", "Отвязать"), panel, red)
	} else if e.index >= 0 {
		label := tr("Delete", "Удалить")
		if e.confirmDelete {
			label = tr("Delete now?", "Точно удалить?")
		}
		button(margin, 136, label, panel, red)
	}
	button(settingsAction-110, 100, tr("Cancel", "Отмена"), panel, white)
	bg, fg = mint, dark
	if e.recording {
		bg, fg = panel, dim
	}
	button(settingsAction, 134, tr("Save", "Сохранить"), bg, fg)
}
