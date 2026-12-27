package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/localfile"
)

func TestSavedSearches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "regex.json")
	if entries, err := loadStash(path); len(entries) != 0 || err != nil {
		t.Fatal(entries, err)
	}
	const pattern = `"\d+% (огн|cold)"`
	entries := []stashEntry{{Title: "Огонь и холод", Regex: pattern}, {Regex: pattern, Bound: true}, {Title: "   ", Regex: "  jewel "}}
	if err := localfile.WriteJSON(path, entries); err != nil {
		t.Fatal(err)
	}
	got, err := loadStash(path)
	if err != nil || !slices.Equal(got, entries) || got[0].label() != "Огонь и холод" || got[1].label() != pattern || got[2].label() != "  jewel " {
		t.Fatal(got, err)
	}
	if e, ok := boundStash(got); !ok || e != entries[1] {
		t.Fatal("bound search not restored", e)
	}
	entries[2].Bound = true
	if err := localfile.WriteJSON(path, entries); err != nil {
		t.Fatal(err)
	}
	if got, err := loadStash(path); err != nil || !got[1].Bound || got[2].Bound {
		t.Fatal("expected a single bound search", got, err)
	}
	for _, invalid := range []string{"", " ", "a\nb", "a\x00b", "a\tb", strings.Repeat("x", 2049)} {
		if (stashEntry{Regex: invalid}).valid() {
			t.Fatal("invalid search accepted")
		}
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadStash(path); err == nil {
		t.Fatal("damaged file was silently accepted")
	}
}

func TestStashInput(t *testing.T) {
	const text = `"^\d+|огонь💎"`
	units := utf16.Encode([]rune(text))
	keys := stashInput(text)
	if len(keys) != 6+2*len(units) {
		t.Fatal(keys)
	}
	for i, vk := range []uint16{0x11, 'F', 'F', 'A', 'A', 0x11} {
		if keys[i].vk != vk || (keys[i].flags == 2) != (i == 2 || i == 4 || i == 5) {
			t.Fatal("focus search and select existing text", keys)
		}
	}
	for i, v := range units {
		down, up := keys[6+2*i], keys[7+2*i]
		if down.vk != 0 || up.vk != 0 || down.scan != v || up.scan != v || down.flags != 4 || up.flags != 6 {
			t.Fatal("expected literal Unicode", i, down, up)
		}
	}
}

func TestStashPaging(t *testing.T) {
	p := stashPanel{entries: make([]stashEntry, 9)}
	for range 10 {
		p.scroll(-120)
	}
	if p.offset != 3 || p.rowAt(30, stashTop+5*stashRow) != 8 || p.rowAt(30, stashTop-1) != -1 || p.rowAt(30, stashTop+stashRow-1) != -1 {
		t.Fatal(p)
	}
	for range 10 {
		p.scroll(120)
	}
	if p.offset != 0 || p.rowAt(stashEdit, stashTop) != 0 {
		t.Fatal(p)
	}
}

// Exercise the real child controls and persistence with no game target.
func checkStashEditor(t *testing.T) {
	t.Helper()
	app.game = 0
	app.configDir = t.TempDir()
	app.openStash()
	u := &app.ui
	click := func(x, y int) {
		app.click(u.px(x), u.px(y))
		updateWindow.Call(app.hwnd)
	}
	set := func(index int, text string) {
		h := u.stash.fields[index]
		if h == 0 {
			t.Fatal("missing regex input")
		}
		sendMessage.Call(h, 0xc, 0, uintptr(unsafe.Pointer(wide(text))))
	}
	click(stashAction+8, 60)
	click(stashAction+8, stashButtons+8)
	if u.stash.err == "" || len(u.stash.entries) != 0 {
		t.Fatal("blank search saved")
	}
	const pattern = `"\d+%|кольцо"`
	set(1, pattern)
	click(stashAction+8, stashButtons+8)
	app.hide()
	app.openStash()
	p := u.stash
	if len(p.entries) != 1 || p.entries[0].label() != pattern {
		t.Fatal(p)
	}
	click(stashEdit+8, stashTop+8)
	regex := p.fields[1]
	sendMessage.Call(regex, 0xb1, 2, 2)
	for _, mods := range []uint8{0, modCtrl | modAlt, modCtrl | modShift} {
		if selectAll(regex, 'A', mods) {
			t.Fatal("consumed a typed character", mods)
		}
	}
	if selectAll(app.hwnd, 'A', modCtrl) || selectAll(regex, 'C', modCtrl) || !selectAll(regex, 'A', modCtrl) {
		t.Fatal("Ctrl+A should only affect text fields")
	}
	if sel, _, _ := sendMessage.Call(regex, 0xb0, 0, 0); int(sel&0xffff) != 0 || int(sel>>16) != utf16Len(pattern) {
		t.Fatal("text not selected", sel)
	}
	set(0, "Название")
	if !app.stashEditorKey(p.fields[0], 13) || p.entries[0].label() != "Название" || p.entries[0].Regex != pattern {
		t.Fatal(p)
	}
	click(stashBind+8, stashTop+8)
	if entries, err := loadStash(app.stashPath()); err != nil || !entries[0].Bound {
		t.Fatal("search was not bound", entries, err)
	}
	click(stashEdit+8, stashTop+8)
	click(stashAction+8, stashButtons+8)
	if !p.entries[0].Bound {
		t.Fatal("editing released the bound search")
	}
	click(stashAction+8, 60)
	set(1, "second")
	click(stashAction+8, stashButtons+8)
	click(stashBind+8, stashTop+stashRow+8)
	if p.entries[0].Bound || !p.entries[1].Bound {
		t.Fatal("binding must move to the new search", p.entries)
	}
	click(stashBind+8, stashTop+stashRow+8)
	if _, ok := boundStash(p.entries); ok {
		t.Fatal("second click must unbind", p.entries)
	}
	app.explainBoundRegex(true)
	p = u.stash
	if !u.visible || p.err == "" || len(p.entries) != 2 {
		t.Fatal("missing hint without a bound search", p)
	}
	click(stashEdit+8, stashTop+stashRow+8)
	click(margin+8, stashButtons+8)
	click(margin+8, stashButtons+8)
	click(stashEdit+8, stashTop+8)
	set(1, "draft")
	app.stashEditorKey(p.fields[1], 27)
	if p.entries[0].Regex != pattern || p.fields[0] != 0 {
		t.Fatal("cancel failed")
	}
	click(pinLeft+10, 15)
	pin := app.stashPin()
	if pin == nil || u.visible || pin.ui.stash != p || pin.prices.link != "" {
		t.Fatal("stash pin failed")
	}
	app.present(item.Example)
	if !pin.ui.visible || !u.visible || app.stashPin() != pin {
		t.Fatal("pin lost during check")
	}
	app.hide()
	pin.click(pin.ui.px(stashEdit+8), pin.ui.px(stashTop+8))
	setTitle := p.fields[0]
	if setTitle == 0 {
		t.Fatal("no pinned editor")
	}
	sendMessage.Call(setTitle, 0xc, 0, uintptr(unsafe.Pointer(wide("Pinned"))))
	pin.stashEditorKey(setTitle, 13)
	if entries, err := loadStash(app.stashPath()); err != nil || len(entries) != 1 || entries[0].Title != "Pinned" {
		t.Fatal(entries, err)
	}
	pin.click(pin.ui.px(pinLeft+10), pin.ui.px(15))
	if app.stashPin() != nil || u.stash != p || !u.visible {
		t.Fatal("stash unpin failed")
	}
	click(stashEdit+8, stashTop+8)
	click(margin+8, stashButtons+8)
	if len(p.entries) != 1 || !p.confirmDelete {
		t.Fatal("missing deletion confirmation")
	}
	click(margin+8, stashButtons+8)
	if entries, err := loadStash(app.stashPath()); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	click(stashAction+8, 60)
	app.hide()
	if u.stash != nil || p.fields != [2]uintptr{} {
		t.Fatal("editors survived hide")
	}
}
