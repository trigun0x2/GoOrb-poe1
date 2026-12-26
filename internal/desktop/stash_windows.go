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
	stashHeight  = 386
	stashTop     = 114
	stashRows    = 6
	stashRow     = 38
	stashEdit    = width - margin - 44
	stashBind    = stashEdit - 48
	stashAction  = width - margin - 134
	stashButtons = 331
)

type stashEntry struct {
	Title string `json:"title,omitempty"`
	Regex string `json:"regex"`
	// At most one entry is entered by the bound regex shortcut.
	Bound bool `json:"bound,omitempty"`
}

func (e stashEntry) label() string {
	if title := strings.TrimSpace(e.Title); title != "" {
		return title
	}
	return e.Regex
}

// PoE interprets the pattern. Preserve quotes, escapes and spaces literally.
func (e stashEntry) valid() bool {
	return strings.TrimSpace(e.Regex) != "" &&
		!strings.ContainsFunc(e.Title, unicode.IsControl) && !strings.ContainsFunc(e.Regex, unicode.IsControl) &&
		len(utf16.Encode([]rune(e.Title))) <= 128 && len(utf16.Encode([]rune(e.Regex))) <= 2048
}

type stashPanel struct {
	game                      uintptr
	entries                   []stashEntry
	offset, index, hovered    int
	fields                    [2]uintptr
	confirmDelete, loadFailed bool
	err                       string
}

func (a *application) stashPath() string {
	return filepath.Join(a.root().configDir, "regex.json")
}

func (a *application) stashPin() *application {
	for _, p := range a.pins {
		if p.ui.stash != nil {
			return p
		}
	}
	return nil
}

func loadStash(path string) ([]stashEntry, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []stashEntry
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, err
	}
	bound := false
	for i, entry := range entries {
		if !entry.valid() {
			return nil, errors.New("invalid stash entry")
		}
		entries[i].Bound = entry.Bound && !bound
		bound = bound || entry.Bound
	}
	return entries, nil
}

func (a *application) toggleStash() {
	if a.demo || a.game == 0 || foreground() != a.game || !isGame(a.game) {
		slog.Info("regex shortcut ignored", "reason", "game not active")
		return
	}
	// A late clipboard update must not replace the newly opened picker.
	a.cancelCopy()
	if p := a.stashPin(); p != nil {
		setWindowPos.Call(p.hwnd, ^uintptr(0), 0, 0, 0, 0, 0x53)
		slog.Info("regex shortcut", "action", "show pinned list")
		return
	}
	if a.ui.stash != nil {
		a.hide()
		slog.Info("regex shortcut", "action", "close")
		return
	}
	a.openStash()
	slog.Info("regex shortcut", "action", "open", "visible", a.ui.visible, "chat_guard", a.chat.guarded())
}

func (a *application) openStash() {
	a.hide()
	entries, err := loadStash(a.stashPath())
	p := &stashPanel{game: a.game, entries: entries, index: -1, hovered: -1}
	if err != nil {
		p.loadFailed = true
		p.err = a.language().Text("Could not read regex.json", "Не удалось прочитать regex.json")
	}
	a.ui.stash = p
	a.generation++
	a.showPanel(cursor())
}

func (p *stashPanel) scroll(delta int) {
	if p.fields[0] != 0 {
		return
	}
	step := 1
	if delta > 0 {
		step = -1
	}
	p.offset = max(0, min(p.offset+step, len(p.entries)-stashRows))
	p.hovered = -1
}

// Focus the in-game search and replace its contents without using the
// clipboard. Never press Enter or interpret the text as a command.
func stashInput(text string) []keyInput {
	return appendText([]keyInput{
		{kind: 1, vk: 0x11}, {kind: 1, vk: 'F'}, {kind: 1, vk: 'F', flags: 2},
		{kind: 1, vk: 'A'}, {kind: 1, vk: 'A', flags: 2}, {kind: 1, vk: 0x11, flags: 2},
	}, text)
}

func (e stashEntry) send() bool {
	keys := stashInput(e.Regex)
	n, _, _ := sendInput.Call(uintptr(len(keys)), uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0]))
	return n == uintptr(len(keys))
}

func boundStash(entries []stashEntry) (stashEntry, bool) {
	i := slices.IndexFunc(entries, func(e stashEntry) bool { return e.Bound })
	if i < 0 {
		return stashEntry{}, false
	}
	return entries[i], true
}

// Enter the bound search without opening the list. The game window may have no
// search field open. GoOrb cannot see that, so the keys are sent regardless.
func (a *application) pasteBoundRegex() {
	if a.demo || a.pending || a.chat.guarded() || a.ui.edit != 0 || a.game == 0 || foreground() != a.game || !isGame(a.game) {
		slog.Info("bound regex ignored")
		return
	}
	entries, err := loadStash(a.stashPath())
	e, ok := boundStash(entries)
	if err != nil || !ok {
		a.explainBoundRegex(err == nil)
		return
	}
	if activeModifiers() != 0 || pressed(13) {
		return
	}
	if !e.send() {
		slog.Warn("bound regex blocked")
		a.showError(a.language().Text("Could not enter the search • Check game privileges", "Не удалось ввести строку поиска • Проверь права игры"))
		return
	}
	if a.ui.stash != nil {
		a.hide()
	}
	slog.Info("bound regex delivered to Windows")
}

// Show the list where a regex can be bound. A pinned list is already on screen.
func (a *application) explainBoundRegex(loaded bool) {
	target := a.stashPin()
	if target == nil {
		a.openStash()
		target = a
	}
	if loaded {
		p := target.ui.stash
		p.err = target.language().Text("No bound regex. Click a lightning bolt.", "Regex не выбран. Нажми на молнию в списке.")
	}
	target.redraw()
}

// Binding one search releases the previous one. Clicking it again unbinds it.
func (a *application) bindStash(index int) {
	p := a.ui.stash
	next := slices.Clone(p.entries)
	for i := range next {
		next[i].Bound = i == index && !p.entries[i].Bound
	}
	if err := localfile.WriteJSON(a.stashPath(), next); err != nil {
		p.err = a.language().Text("Could not save regex.json", "Не удалось сохранить regex.json")
	} else {
		p.entries = next
	}
	a.redraw()
}

func (a *application) stashHint() string {
	tr := a.language().Text
	if _, ok := boundStash(a.ui.stash.entries); !ok {
		return tr("Open the stash or a vendor, then select a search.", "Открой тайник или торговца и выбери запрос.")
	}
	key := a.root().shortcuts().Bound.String()
	if key == "" {
		return tr("Set its key in Settings: Paste bound regex.", "Назначь клавишу вставки в настройках.")
	}
	return fmt.Sprintf(tr("%s enters the bound search.", "%s вводит выбранный запрос."), key)
}

func (a *application) applyStash(e stashEntry) {
	p := a.ui.stash
	root := a.root()
	if p == nil || p.fields[0] != 0 || root.demo || root.pending || !e.valid() {
		return
	}
	tr := a.language().Text
	if root.chat != chatClosed {
		p.err = tr("Close the panel, press Esc in PoE and retry", "Закрой панель, нажми Esc в PoE и повтори")
		return
	}
	if p.game == 0 || p.game != root.game || !isGame(p.game) || foreground() != p.game {
		p.err = tr("Focus PoE first", "Вернись в PoE")
		return
	}
	if activeModifiers() != 0 || pressed(13) {
		p.err = tr("Release modifier keys and try again", "Отпусти клавиши и повтори выбор")
		return
	}
	if !e.send() {
		p.err = tr("Could not enter the search", "Не удалось ввести строку поиска")
		return
	}
	if a.parent == nil {
		a.hide()
	}
}

func (p *stashPanel) closeEditors() {
	for i, h := range p.fields {
		if h != 0 {
			p.fields[i] = 0
			destroyWindow.Call(h)
		}
	}
	p.confirmDelete = false
	p.index = -1
}

func (a *application) editStash(index int) {
	u := &a.ui
	p := u.stash
	p.index, p.err, p.hovered = index, "", -1
	var e stashEntry
	if index >= 0 {
		e = p.entries[index]
	}
	setForeground.Call(a.hwnd)
	for i, value := range []string{e.Title, e.Regex} {
		h := a.textField(value, 124+i*80, 4096)
		if h == 0 {
			p.closeEditors()
			p.err = a.language().Text("Editor unavailable", "Не удалось открыть редактор")
			return
		}
		p.fields[i] = h
	}
	setFocus.Call(p.fields[1])
}

func (a *application) leaveStashEditor() {
	p := a.ui.stash
	p.closeEditors()
	p.err = ""
	if foreground() == a.hwnd && p.game != 0 && isGame(p.game) {
		setForeground.Call(p.game)
	}
	a.redraw()
}

func (a *application) saveStash(remove bool) {
	p := a.ui.stash
	if p.loadFailed || p.fields[0] == 0 {
		return
	}
	tr := a.language().Text
	next := slices.Clone(p.entries)
	if remove {
		if p.index < 0 {
			return
		}
		next = slices.Delete(next, p.index, p.index+1)
	} else {
		e := stashEntry{Title: strings.TrimSpace(editorText(p.fields[0])), Regex: editorText(p.fields[1])}
		if !e.valid() {
			p.err = tr("Enter a regex (1–2048) and a title up to 128 characters", "Введи regex (1–2048), название до 128 знаков")
			a.redraw()
			return
		}
		if p.index < 0 {
			next = append(next, e)
		} else {
			e.Bound = next[p.index].Bound
			next[p.index] = e
		}
	}
	if err := localfile.WriteJSON(a.stashPath(), next); err != nil {
		p.err = tr("Could not save regex.json", "Не удалось сохранить regex.json")
		a.redraw()
		return
	}
	p.entries = next
	if p.index < 0 {
		p.offset = len(next) - 1
	}
	p.offset = max(0, min(p.offset, len(next)-stashRows))
	a.leaveStashEditor()
}

func (a *application) stashEditorKey(h, key uintptr) bool {
	p := a.ui.stash
	if h == 0 || h != p.fields[0] && h != p.fields[1] {
		return false
	}
	switch key {
	case 9:
		target := p.fields[0]
		if h == target {
			target = p.fields[1]
		}
		setFocus.Call(target)
	case 13:
		a.saveStash(false)
	case 27:
		a.leaveStashEditor()
	default:
		return false
	}
	return true
}

func (p *stashPanel) rowAt(x, y int) int {
	if p.fields[0] != 0 || x < margin || x >= width-margin || y < stashTop || y >= stashTop+stashRows*stashRow || (y-stashTop)%stashRow >= stashRow-4 {
		return -1
	}
	index := p.offset + (y-stashTop)/stashRow
	if index >= len(p.entries) {
		return -1
	}
	return index
}

func (a *application) clickStash(x, y int) {
	p := a.ui.stash
	if x < margin || x >= width-margin || p.loadFailed {
		return
	}
	if p.fields[0] != 0 {
		for i, h := range p.fields {
			if top := 117 + i*80; y >= top && y < top+36 {
				setFocus.Call(h)
				return
			}
		}
		if y < stashButtons || y >= stashButtons+34 {
			return
		}
		switch {
		case x >= stashAction:
			a.saveStash(false)
		case x >= stashAction-110 && x < stashAction-10:
			a.leaveStashEditor()
		case p.index >= 0 && x < margin+136:
			if p.confirmDelete {
				a.saveStash(true)
			} else {
				p.confirmDelete = true
			}
		}
		return
	}
	p.err = ""
	switch {
	case y >= 48 && y < 80 && x >= stashAction:
		a.editStash(-1)
	case len(p.entries) > stashRows && y >= 350 && y < 378 && x >= width-margin-80:
		if x < width-margin-40 {
			p.scroll(1)
		} else {
			p.scroll(-1)
		}
	default:
		if i := p.rowAt(x, y); i >= 0 {
			switch {
			case x >= stashEdit:
				a.editStash(i)
			case x >= stashBind:
				a.bindStash(i)
			default:
				a.applyStash(p.entries[i])
			}
		}
	}
}

func (a *application) drawStash() {
	u := &a.ui
	p := u.stash
	tr := a.language().Text
	button := func(x, y, w, h int, text string, bg, fg uintptr) {
		u.rounded(x, y, w, h, bg)
		u.text(x, y, w, h, 3, fg, text, true)
	}
	if p.fields[0] != 0 {
		title := tr("New regex", "Новый regex")
		if p.index >= 0 {
			title = tr("Edit regex", "Изменить regex")
			label := tr("Delete", "Удалить")
			if p.confirmDelete {
				label = tr("Delete now?", "Точно удалить?")
			}
			button(margin, stashButtons, 136, 34, label, panel, red)
		}
		u.text(margin, 46, 340, 32, 1, gold, title, false)
		for i, label := range []string{tr("Title  ·  optional", "Название  ·  необязательно"), "Regex"} {
			y := 93 + i*80
			u.text(margin, y, 400, 20, 3, dim, label, false)
			u.rounded(margin, y+24, width-2*margin, 36, lineColor)
			u.rounded(margin+1, y+25, width-2*margin-2, 34, panel)
		}
		u.text(margin, 244, width-2*margin, 26, 5, dim, tr("Leave the title blank to show the regex in the list.", "Без названия в списке будет сам regex."), false)
		u.text(margin, 282, width-2*margin, 28, 5, red, p.err, false)
		button(stashAction-110, stashButtons, 100, 34, tr("Cancel", "Отмена"), panel, white)
		button(stashAction, stashButtons, 134, 34, tr("Save", "Сохранить"), mint, dark)
		return
	}
	u.text(margin, 46, 286, 34, 1, gold, tr("Stash search", "Поиск в тайнике"), false)
	if !p.loadFailed {
		button(stashAction, 48, 134, 32, tr("+  Add regex", "+  Добавить"), mint, dark)
	}
	u.text(margin, 83, width-2*margin, 24, 5, dim, a.stashHint(), false)
	if len(p.entries) == 0 && !p.loadFailed {
		u.text(margin, 184, width-2*margin, 32, 3, white, tr("No saved searches", "Сохранённых запросов пока нет"), true)
		u.text(margin, 219, width-2*margin, 24, 5, dim, tr("Add a regex or plain search text.", "Добавь regex или обычную строку поиска."), true)
	}
	end := min(len(p.entries), p.offset+stashRows)
	for i, e := range p.entries[p.offset:end] {
		y := stashTop + i*stashRow
		bg, fg := uintptr(panel), uintptr(white)
		if p.offset+i == p.hovered {
			bg, fg = selected, mint
		}
		u.rounded(margin, y, stashBind-margin-4, stashRow-4, bg)
		u.text(margin+11, y, stashBind-margin-24, stashRow-4, 0, fg, e.label(), false)
		bg, fg = panel, dim
		if e.Bound {
			bg, fg = mint, dark
		}
		u.rounded(stashBind, y, 44, stashRow-4, bg)
		u.text(stashBind, y, 44, stashRow-4, actionFont, fg, "\ue945", true)
		u.rounded(stashEdit, y, 44, stashRow-4, panel)
		u.text(stashEdit, y, 44, stashRow-4, actionFont, mint, "\ue70f", true)
	}
	if p.err != "" {
		u.text(margin, 350, width-2*margin-82, 28, 5, red, p.err, false)
	} else if end > 0 {
		u.text(margin, 350, 240, 28, 5, dim, fmt.Sprintf("%d–%d / %d", p.offset+1, end, len(p.entries)), false)
	}
	if len(p.entries) > stashRows {
		for i, arrow := range []string{"↑", "↓"} {
			x := width - margin - 80 + i*40
			u.rounded(x, 350, 38, 28, panel)
			u.text(x, 350, 38, 28, symbolFont, white, arrow, true)
		}
	}
}
