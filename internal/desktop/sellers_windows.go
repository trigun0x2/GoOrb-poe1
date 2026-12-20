package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/localfile"
)

type sellerAccounts struct {
	Self    string   `json:"self"`
	Friends []string `json:"friends"`
}

// Keep the full account discriminator. Different players can share a name.
func (s sellerAccounts) isFriend(name string) bool {
	for _, friend := range s.Friends {
		if strings.EqualFold(name, friend) {
			return true
		}
	}
	return false
}

func (a *application) sellerLabel(name string) (string, uintptr) {
	s := a.root().sellers
	if name != "" && strings.EqualFold(name, s.Self) {
		return a.language().Text("You", "Вы"), gold
	}
	if s.isFriend(name) {
		return a.language().Text("Friend", "Друг"), listingBlue
	}
	return "", white
}

const (
	sellerHeight  = 414
	sellerButtons = sellerHeight - 52
	// Reserve the last character of the edit buffer to detect oversized pastes.
	friendLimit = 4095
)

func sellerNames(self, friends string) (sellerAccounts, bool) {
	valid := func(name string) bool {
		return len(name) <= 128 && !strings.ContainsFunc(name, unicode.IsControl)
	}
	s := sellerAccounts{Self: strings.TrimSpace(self)}
	if utf16Len(self) > 128 || !valid(s.Self) || utf16Len(friends) > friendLimit {
		return sellerAccounts{}, false
	}
	for line := range strings.SplitSeq(friends, "\n") {
		name := strings.TrimSpace(line)
		if !valid(name) {
			return sellerAccounts{}, false
		}
		if name != "" && !strings.EqualFold(name, s.Self) && !s.isFriend(name) {
			s.Friends = append(s.Friends, name)
		}
	}
	return s, utf16Len(strings.Join(s.Friends, "\r\n")) <= friendLimit
}

func (a *application) sellerPath() string {
	return filepath.Join(a.configDir, "sellers.json")
}

func (a *application) loadSellers() bool {
	data, err := os.ReadFile(a.sellerPath())
	if errors.Is(err, os.ErrNotExist) {
		a.sellers = sellerAccounts{}
		return true
	}
	var saved *sellerAccounts
	if err != nil || json.Unmarshal(data, &saved) != nil || saved == nil {
		return false
	}
	next, ok := sellerNames(saved.Self, strings.Join(saved.Friends, "\r\n"))
	if ok {
		a.sellers = next
	}
	return ok
}

type sellerEditor struct {
	self, friends uintptr
	err           string
}

func (a *application) openSellers() {
	tr := a.language().Text
	if !a.loadSellers() {
		showMessage("GoOrb", tr("Could not read sellers.json", "Не удалось прочитать sellers.json"), 0x30)
		return
	}
	a.hide()
	e := &sellerEditor{}
	a.ui.sellerEditor = e
	a.generation++
	a.showPanel(cursor())
	if !a.ui.visible {
		return
	}
	setForeground.Call(a.hwnd)
	if !a.createSellerFields(a.sellers.Self, strings.Join(a.sellers.Friends, "\r\n")) {
		a.showError(tr("Editor unavailable", "Не удалось открыть редактор"))
		return
	}
	setFocus.Call(e.self)
	sendMessage.Call(e.self, 0xb1, 0, ^uintptr(0))
}

func (a *application) createSellerFields(self, friends string) bool {
	e := a.ui.sellerEditor
	e.self = a.textField(self, 137, 129)
	// Multiline EDIT with a vertical scrollbar, automatic scrolling and Enter.
	e.friends = a.editField(friends, 207, 108, friendLimit+1, 0x50201044)
	return e.self != 0 && e.friends != 0
}

func (a *application) saveSellers() {
	e := a.ui.sellerEditor
	if e == nil || e.self == 0 || e.friends == 0 {
		return
	}
	tr := a.language().Text
	next, ok := sellerNames(editorText(e.self), editorText(e.friends))
	if !ok {
		e.err = tr("Check account names or shorten the list", "Проверь имена аккаунтов или сократи список")
		a.redraw()
		return
	}
	if err := localfile.WriteJSON(a.sellerPath(), next); err != nil {
		e.err = tr("Could not save sellers.json", "Не удалось сохранить sellers.json")
		a.redraw()
		return
	}
	a.sellers = next
	a.hide()
	for _, pin := range a.pins {
		pin.redraw()
	}
}

func (a *application) sellerKey(h, key uintptr) bool {
	e := a.ui.sellerEditor
	if h != e.self && h != e.friends && h != a.hwnd {
		return false
	}
	switch {
	case key == vkEscape:
		a.hide()
	case key == 13 && pressed(0x11):
		a.saveSellers()
	case key == 9 || key == 13 && h == e.self:
		if h == e.self {
			setFocus.Call(e.friends)
		} else {
			setFocus.Call(e.self)
		}
	default:
		return false
	}
	return true
}

func (a *application) clickSellers(x, y int) {
	if x < margin || x >= width-margin {
		return
	}
	e := a.ui.sellerEditor
	switch {
	case y >= 106 && y < 166:
		setFocus.Call(e.self)
	case y >= 176 && y < 322:
		setFocus.Call(e.friends)
	case y >= sellerButtons && y < sellerButtons+34:
		switch {
		case x >= stashAction:
			a.saveSellers()
		case x >= stashAction-110 && x < stashAction-10:
			a.hide()
		}
	}
}

func (a *application) drawSellers() {
	u := &a.ui
	tr := a.language().Text
	w := width - 2*margin
	u.text(margin, 43, w, 32, 1, white, tr("Me & friends", "Я и друзья"), false)
	u.text(margin, 76, w, 20, 5, dim, tr("Account name from Seller, e.g. Exile#1234", "Аккаунт из столбца «Продавец», например Exile#1234"), false)
	field := func(y, height int, tint uintptr, label string) {
		u.fill(margin, y+5, 3, 12, tint)
		u.text(margin+10, y, w-10, 22, 3, tint, label, false)
		u.rounded(margin, y+24, w, height, lineColor)
		u.rounded(margin+1, y+25, w-2, height-2, panel)
	}
	field(106, 36, gold, tr("You", "Вы"))
	field(176, 122, listingBlue, tr("Friends  ·  one per line", "Друзья  ·  по одному на строку"))
	hint, tint := tr("Saved on this PC  ·  Ctrl+Enter to save", "Хранится на этом ПК  ·  Ctrl+Enter для сохранения"), uintptr(dim)
	if u.sellerEditor.err != "" {
		hint, tint = u.sellerEditor.err, red
	}
	u.text(margin, 325, w, 28, 5, tint, hint, false)
	u.rounded(stashAction-110, sellerButtons, 100, 34, panel)
	u.text(stashAction-110, sellerButtons, 100, 34, 3, white, tr("Cancel", "Отмена"), true)
	u.rounded(stashAction, sellerButtons, 134, 34, mint)
	u.text(stashAction, sellerButtons, 134, 34, 3, dark, tr("Save", "Сохранить"), true)
}
