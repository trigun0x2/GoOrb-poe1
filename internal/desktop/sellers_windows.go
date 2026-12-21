package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/localfile"
)

type sellerAccounts struct {
	Self    string   `json:"self"`
	Friends []string `json:"friends"`
	Enemies []string `json:"enemies,omitempty"`
}

// Keep the full account discriminator. Different players can share a name.
func hasAccount(accounts []string, name string) bool {
	for _, account := range accounts {
		if strings.EqualFold(name, account) {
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
	if hasAccount(s.Friends, name) {
		return a.language().Text("Friend", "Друг"), listingBlue
	}
	if hasAccount(s.Enemies, name) {
		return a.language().Text("Enemy", "Враг"), red
	}
	return "", white
}

const (
	sellerHeight  = settingsHeight
	selfY         = 96
	friendsY      = 160
	enemiesY      = 288
	listHeight    = 98
	sellerButtons = sellerHeight - 52
	// Reserve the last character of the edit buffer to detect oversized pastes.
	accountListLimit = 4095
)

var errAccountConflict = errors.New("account in both lists")

func sellerNames(self, friends, enemies string) (sellerAccounts, error) {
	valid := func(name string) bool {
		return len(name) <= 128 && !strings.ContainsFunc(name, unicode.IsControl)
	}
	s := sellerAccounts{Self: strings.TrimSpace(self)}
	if utf16Len(self) > 128 || !valid(s.Self) {
		return sellerAccounts{}, errors.New("invalid account")
	}
	parse := func(raw string) ([]string, error) {
		if utf16Len(raw) > accountListLimit {
			return nil, errors.New("account list too long")
		}
		var list []string
		for line := range strings.SplitSeq(raw, "\n") {
			name := strings.TrimSpace(line)
			if !valid(name) {
				return nil, errors.New("invalid account")
			}
			if name != "" && !strings.EqualFold(name, s.Self) && !hasAccount(list, name) {
				list = append(list, name)
			}
		}
		if utf16Len(strings.Join(list, "\r\n")) > accountListLimit {
			return nil, errors.New("account list too long")
		}
		return list, nil
	}
	var err error
	if s.Friends, err = parse(friends); err != nil {
		return sellerAccounts{}, err
	}
	if s.Enemies, err = parse(enemies); err != nil {
		return sellerAccounts{}, err
	}
	for _, name := range s.Enemies {
		if hasAccount(s.Friends, name) {
			return sellerAccounts{}, errAccountConflict
		}
	}
	return s, nil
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
	next, err := sellerNames(saved.Self, strings.Join(saved.Friends, "\r\n"), strings.Join(saved.Enemies, "\r\n"))
	if err == nil {
		a.sellers = next
	}
	return err == nil
}

type sellerEditor struct {
	self, friends, enemies uintptr
	err                    string
}

func (a *application) openSellers() {
	tr := a.language().Text
	if !a.loadSellers() {
		showMessage("GoOrb", tr("Could not read sellers.json", "Не удалось прочитать sellers.json"), 0x30)
		return
	}
	e := &sellerEditor{}
	a.settings.sellerEditor = e
	a.settings.redraw()
	if !a.createSellerFields(a.sellers.Self, strings.Join(a.sellers.Friends, "\r\n"), strings.Join(a.sellers.Enemies, "\r\n")) {
		a.settings.closeEditor()
		showMessage("GoOrb", tr("Editor unavailable", "Не удалось открыть редактор"), 0x30)
		return
	}
	setFocus.Call(e.self)
	sendMessage.Call(e.self, 0xb1, 0, ^uintptr(0))
}

func (a *application) createSellerFields(self, friends, enemies string) bool {
	e := a.settings.sellerEditor
	e.self = a.settings.canvas.editField(a.settings.hwnd, settingsWidth, self, selfY+31, 23, 129, 0x50000080)
	// Multiline EDIT with a vertical scrollbar, automatic scrolling and Enter.
	e.friends = a.settings.canvas.editField(a.settings.hwnd, settingsWidth, friends, friendsY+31, listHeight-14, accountListLimit+1, 0x50201044)
	e.enemies = a.settings.canvas.editField(a.settings.hwnd, settingsWidth, enemies, enemiesY+31, listHeight-14, accountListLimit+1, 0x50201044)
	return e.self != 0 && e.friends != 0 && e.enemies != 0
}

func (a *application) saveSellers() {
	e := a.settings.sellerEditor
	if e == nil || e.self == 0 || e.friends == 0 || e.enemies == 0 {
		return
	}
	tr := a.language().Text
	next, err := sellerNames(editorText(e.self), editorText(e.friends), editorText(e.enemies))
	if err != nil {
		e.err = tr("Check account names or shorten the list", "Проверь имена аккаунтов или сократи список")
		if errors.Is(err, errAccountConflict) {
			e.err = tr("Keep each account in only one list", "Один аккаунт есть и в друзьях, и во врагах")
		}
		a.settings.redraw()
		return
	}
	if err := localfile.WriteJSON(a.sellerPath(), next); err != nil {
		e.err = tr("Could not save sellers.json", "Не удалось сохранить sellers.json")
		a.settings.redraw()
		return
	}
	a.sellers = next
	a.redraw()
	a.settings.closeEditor()
	for _, pin := range a.pins {
		pin.redraw()
	}
}

func (a *application) sellerKey(h, key uintptr) bool {
	e := a.settings.sellerEditor
	if h != e.self && h != e.friends && h != e.enemies && h != a.settings.hwnd {
		return false
	}
	switch {
	case key == vkEscape:
		a.settings.closeEditor()
	case key == vkEnter && pressed(0x11):
		a.saveSellers()
	case key == vkEnter && h == e.self:
		setFocus.Call(e.friends)
	case key == vkTab:
		fields := []uintptr{e.self, e.friends, e.enemies}
		step := 1
		if pressed(vkShift) {
			step = -1
		}
		i := slices.Index(fields, h)
		setFocus.Call(fields[(i+step+len(fields))%len(fields)])
	default:
		return false
	}
	return true
}

func (a *application) clickSellers(x, y int) {
	if x < margin || x >= settingsWidth-margin {
		return
	}
	e := a.settings.sellerEditor
	switch {
	case y >= selfY && y < selfY+60:
		setFocus.Call(e.self)
	case y >= enemiesY && y < enemiesY+24+listHeight:
		setFocus.Call(e.enemies)
	case y >= friendsY && y < friendsY+24+listHeight:
		setFocus.Call(e.friends)
	case y >= sellerButtons && y < sellerButtons+34:
		switch {
		case x >= settingsAction:
			a.saveSellers()
		case x >= settingsAction-110 && x < settingsAction-10:
			a.settings.closeEditor()
		}
	}
}

func (a *application) drawSellers() {
	u := &a.settings.canvas
	tr := a.language().Text
	w := settingsWidth - 2*margin
	u.text(margin, 39, w, 32, 1, white, tr("Me, friends & enemies", "Я, друзья и враги"), false)
	u.text(margin, 71, w, 20, 5, dim, tr("Account name from Seller, e.g. Exile#1234", "Аккаунт из столбца «Продавец», например Exile#1234"), false)
	field := func(y, height int, tint uintptr, label string) {
		u.fill(margin, y+5, 3, 12, tint)
		u.text(margin+10, y, w-10, 22, 3, tint, label, false)
		u.rounded(margin, y+24, w, height, lineColor)
		u.rounded(margin+1, y+25, w-2, height-2, panel)
	}
	field(selfY, 36, gold, tr("You", "Вы"))
	field(enemiesY, listHeight, red, tr("Enemies  ·  one per line", "Враги  ·  по одному на строку"))
	field(friendsY, listHeight, listingBlue, tr("Friends  ·  one per line", "Друзья  ·  по одному на строку"))
	hint, tint := tr("Saved on this PC  ·  Ctrl+Enter to save", "Хранится на этом ПК  ·  Ctrl+Enter для сохранения"), uintptr(dim)
	if a.settings.sellerEditor.err != "" {
		hint, tint = a.settings.sellerEditor.err, red
	}
	u.text(margin, sellerButtons-31, w, 28, 5, tint, hint, false)
	u.rounded(settingsAction-110, sellerButtons, 100, 34, panel)
	u.text(settingsAction-110, sellerButtons, 100, 34, 3, white, tr("Cancel", "Отмена"), true)
	u.rounded(settingsAction, sellerButtons, 134, 34, mint)
	u.text(settingsAction, sellerButtons, 134, 34, 3, dark, tr("Save", "Сохранить"), true)
}
