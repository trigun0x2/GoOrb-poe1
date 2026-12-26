package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/localfile"
)

func TestCommandMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	for raw, want := range map[string]commandKeys{
		"[3,0,9,10]":  {3, 0, 9, 10, 0},
		"[0,6,7,8]":   {0, 6, 7, 8, 3},
		"[5,6,7,8,0]": {5, 6, 7, 8, 0},
	} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if got := loadCommandKeys(path); got != want {
			t.Fatal(raw, got)
		}
	}
}

func TestCustomBindings(t *testing.T) {
	a := application{cfg: config.Config{Hotkey: "CTRL+D"}, configDir: t.TempDir(), commands: commandKeys{5, 6, 7, 8, 3}}
	a.loadBindings()
	if a.customInvalid {
		t.Fatal("missing file")
	}
	for _, s := range []string{"", "/", "/ help", "/help\n/clear", "/clear\x00", "text", "/" + strings.Repeat("x", 255)} {
		if validCommand(s) {
			t.Fatal("accepted", s)
		}
	}
	for _, c := range []chord{{'D', modCtrl}, {'C', modCtrl}, {0x20, modShift}, {vkF1 + 2, 0}, {vkF1 + 3, modAlt}, {'A', modWin}, {13, 0}} {
		if a.chordError(c, -1) == "" {
			t.Fatal(c)
		}
	}
	want := []commandBinding{
		{chord{vkF1 + 4, modCtrl}, "/help"},
		{chord{'D', modShift}, "/played"},
		{chord{vkF1 + 9, 0}, "/whois Имя"},
		{chord{'T', modCtrl | modShift}, "/remaining"},
	}
	if err := localfile.WriteJSON(a.bindingPath(), want); err != nil {
		t.Fatal(err)
	}
	a.loadBindings()
	if !slices.Equal(a.custom, want) || a.commandAvailable(0, 10) || a.chordError(want[0].chord, -1) == "" || a.chordError(want[0].chord, 0) != "" {
		t.Fatal(a.custom)
	}
	a.shortcut.key = 'D'
	a.bindCommands()
	for _, b := range append(want, commandBinding{chord{vkF1 + 2, 0}, "/clear"}, commandBinding{chord{vkF1 + 4, 0}, "/hideout"}, commandBinding{chord{'D', modCtrl}, ""}) {
		if cmd, ok := a.shortcutAction(b.Key, b.Mods); !ok || cmd != b.Command || a.shortcutFor(b.Key) == nil {
			t.Fatal(b, cmd)
		}
	}
	a.chat = chatOpened
	if _, ok := a.shortcutAction('D', modShift); ok {
		t.Fatal("command when chat open")
	}
	a.queuedCommand = "/clear"
	a.queuedShortcut.Key = vkF1 + 2
	a.unbind()
	if a.queuedCommand != "" || a.queuedShortcut.Key != 0 || a.shortcutFor('T') != nil {
		t.Fatal("unbind failed")
	}
	if err := localfile.WriteJSON(a.bindingPath(), append(want, want[0])); err != nil {
		t.Fatal(err)
	}
	a.loadBindings()
	if !a.customInvalid || len(a.custom) != 0 {
		t.Fatal("duplicate key loaded")
	}
}

func TestOverlayHotkeys(t *testing.T) {
	a := application{configDir: t.TempDir(), cfg: config.Config{Hotkey: "CTRL+G"}, commands: commandKeys{5, 6, 7, 8, 3}}
	a.loadHotkeys()
	old := a.shortcuts()
	if old.Price.String() != "Ctrl+G" || old.Regex.String() != "Shift+Space" || old.Insta != (chord{}) {
		t.Fatal("legacy configuration", old)
	}
	for _, invalid := range []overlayHotkeys{
		{Price: old.Regex, Regex: old.Regex}, {Price: old.Price, Regex: chord{'C', modCtrl}}, {Price: chord{vkF1 + 4, 0}, Regex: old.Regex},
		{Price: old.Price, Regex: old.Regex, Insta: old.Price}, {Price: old.Price, Regex: old.Regex, Insta: old.Regex},
		{Price: old.Price, Regex: old.Regex, Bound: old.Price}, {Price: old.Price, Regex: old.Regex, Bound: chord{vkF1 + 4, 0}},
	} {
		if err := localfile.WriteJSON(a.hotkeyPath(), invalid); err != nil {
			t.Fatal(err)
		}
		a.loadHotkeys()
		if a.shortcuts() != old {
			t.Fatal("invalid shortcut accepted", invalid)
		}
	}
	keys := overlayHotkeys{Price: chord{'Q', modCtrl}, Regex: chord{'Q', modShift}, Insta: chord{'Q', modCtrl | modShift}, Bound: chord{'Q', modAlt}}
	if err := localfile.WriteJSON(a.hotkeyPath(), keys); err != nil {
		t.Fatal(err)
	}
	a.loadHotkeys()
	a.bindOverlayKeys()
	if a.shortcuts() != keys || a.shortcutFor('G') != nil || a.shortcutFor(0x20) != nil {
		t.Fatal("incorrect keys after reload", a.shortcuts())
	}
	for _, c := range []chord{keys.Price, keys.Regex, keys.Insta, keys.Bound} {
		if _, ok := a.shortcutAction(c.Key, c.Mods); !ok || a.shortcutFor(c.Key) == nil || a.chordError(c, -1) == "" {
			t.Fatal("key not bound or available for chat", c)
		}
	}
	if _, ok := a.shortcutAction('Q', 0); ok {
		t.Fatal("plain Q must pass through")
	}
	a.hotkeys.Price = chord{vkF1 + 9, 0}
	a.custom = []commandBinding{{chord{'Z', modAlt}, "/help"}}
	if a.commandAvailable(0, 10) || a.chordError(a.custom[0].chord, bindRegex) == "" || a.chordError(old.Regex, -1) != "" {
		t.Fatal("shortcut conflicts")
	}
}

func TestUnboundPriceCheck(t *testing.T) {
	a := application{configDir: t.TempDir()}
	keys := a.shortcuts()
	keys.Price = chord{}
	for _, instant := range []chord{{}, {'D', modCtrl}} {
		keys.Insta = instant
		if err := localfile.WriteJSON(a.hotkeyPath(), keys); err != nil {
			t.Fatal(err)
		}
		a.loadHotkeys()
		a.bindOverlayKeys()
		_, handled := a.shortcutAction('D', modCtrl)
		if a.shortcuts() != keys || handled != (instant.Key != 0) || a.shortcuts().priceHint() != instant.String() {
			t.Fatal("unexpected Ctrl+D binding", a.shortcuts(), handled)
		}
	}
}

func TestCopyInput(t *testing.T) {
	c := []keyInput{{kind: 1, vk: 'C'}, {kind: 1, vk: 'C', flags: 2}}
	if !slices.Equal(copyInput(modCtrl, []uint16{0xa2}), c) {
		t.Fatal("must not release physical Ctrl")
	}
	full := copyInput(0, nil)
	if len(full) != 4 || full[0].vk != 0x11 || full[0].flags != 0 || !slices.Equal(full[1:3], c) ||
		full[3].vk != 0x11 || full[3].flags != 2 {
		t.Fatal(full)
	}
	if copyInput(modWin, nil) != nil {
		t.Fatal("copy with the Windows key")
	}
	if got := copyInput(modCtrl|modShift, []uint16{0xa2, 0xa0}); !slices.Equal(got, liftModifiers([]uint16{0xa2, 0xa0}, full)) {
		t.Fatal("held modifiers would change Ctrl+C", got)
	}
}

func TestLiftModifiers(t *testing.T) {
	keys := []keyInput{{kind: 1, vk: 'X'}, {kind: 1, vk: 'X', flags: 2}}
	if !slices.Equal(liftModifiers(nil, keys), keys) {
		t.Fatal("unexpected input without modifiers")
	}
	for _, held := range [][]uint16{{0xa2}, {0xa3}, {0xa0}, {vkLAlt}, {vkRAlt}, {vkLAlt, vkRAlt}, {vkLAlt, 0xa2, 0xa0}} {
		down := map[uint16]bool{}
		for _, vk := range held {
			down[vk] = true
		}
		var typed int
		for i, k := range liftModifiers(held, keys) {
			up := k.flags&2 != 0
			if (k.flags&1 != 0) != (k.vk == 0xa3 || k.vk == vkRAlt) {
				t.Fatal("wrong side of the keyboard", held, i, k)
			}
			if k.vk == 'X' {
				if len(down) != 0 {
					t.Fatal("modifier still down while typing", held, down)
				}
				typed++
				continue
			}
			if up && (k.vk == vkLAlt || k.vk == vkRAlt) && !down[0x11] {
				t.Fatal("Alt released on its own opens the window menu", held)
			}
			if up {
				delete(down, k.vk)
			} else {
				down[k.vk] = true
			}
		}
		if typed != 2 || len(down) != len(held) {
			t.Fatal("modifiers not restored", held, down)
		}
		for _, vk := range held {
			if !down[vk] {
				t.Fatal("wrong modifier restored", held, down)
			}
		}
	}
}

func checkCommandEditor(t *testing.T) {
	t.Helper()
	app.commands = commandKeys{5, 6, 7, 8, 3}
	app.configDir = t.TempDir()
	app.openSettings()
	u := &app.settings
	defer destroyWindow.Call(u.hwnd)
	app.activateSetting(settingChat)
	app.settings.list.index = len(chatCommands)
	app.settingsKey(vkEnter, false)
	e := u.binding
	if e == nil || e.field == 0 {
		t.Fatal("missing command editor")
	}
	sendMessage.Call(e.field, 0xc, 0, uintptr(unsafe.Pointer(wide("/whois Имя"))))
	app.clickBinding(margin+12, bindingKeysY+10)
	if !e.recording || !app.bindingKey(u.hwnd, 0x20) || e.err == "" {
		t.Fatal("invalid binding accepted")
	}
	app.bindingKey(u.hwnd, vkF1+9)
	if e.recording || e.keys.Key != vkF1+9 {
		t.Fatal("failed to capture", e)
	}
	app.clickBinding(settingsAction+8, bindingButtons+8)
	app.loadBindings()
	if u.binding != nil || len(app.custom) != 1 || app.custom[0].Command != "/whois Имя" || app.custom[0].chord != e.keys {
		t.Fatal(app.custom, e)
	}
	if u.list == nil || u.list.choices[u.list.index].label != "/whois Имя" {
		t.Fatal("added command not selected")
	}
	app.settingsKey(vkEnter, false)
	if editorText(u.binding.field) != "/whois Имя" {
		t.Fatal("lost text")
	}
	app.clickBinding(margin+8, bindingButtons+8)
	if !u.binding.confirmDelete {
		t.Fatal("no delete confirmation")
	}
	app.clickBinding(margin+8, bindingButtons+8)
	app.loadBindings()
	if u.binding != nil || app.customInvalid || len(app.custom) != 0 {
		t.Fatal("delete failed")
	}
	app.settingsKey(vkEscape, false)
	app.openBinding(bindPrice)
	if u.binding == nil || !u.binding.recording || u.binding.field != 0 {
		t.Fatal("missing shortcut editor")
	}
	app.bindingKey(u.hwnd, vkF1+9)
	app.clickBinding(settingsAction+8, bindingButtons+8)
	app.openBinding(bindRegex)
	app.bindingKey(u.hwnd, vkF1+9)
	if u.binding.err == "" || !u.binding.recording {
		t.Fatal("duplicate key accepted")
	}
	app.bindingKey(u.hwnd, vkF1+10)
	app.bindingKey(u.hwnd, 13)
	app.loadHotkeys()
	if u.binding != nil || app.shortcuts().Price.String() != "F10" || app.shortcuts().Regex.String() != "F11" {
		t.Fatal("hotkey editor did not save both shortcuts", app.shortcuts())
	}
	before := app.shortcuts()
	app.activateSetting(settingInsta)
	app.bindingKey(u.hwnd, vkF1+11)
	app.bindingKey(u.hwnd, 13)
	app.loadHotkeys()
	if app.shortcuts().Insta.String() != "F12" || app.commandAvailable(0, 12) {
		t.Fatal("instant shortcut was not reserved", app.shortcuts())
	}
	app.activateSetting(settingInsta)
	app.clickBinding(margin+8, bindingButtons+8)
	app.loadHotkeys()
	if u.binding != nil || app.shortcuts() != before {
		t.Fatal("failed to unbind instant shortcut", app.shortcuts())
	}
	app.activateSetting(settingPrice)
	app.clickBinding(margin+8, bindingButtons+8)
	app.loadHotkeys()
	app.bindOverlayKeys()
	if app.shortcuts() != (overlayHotkeys{Regex: before.Regex}) || app.shortcutFor(vkF1+9) != nil {
		t.Fatal("price shortcut restored after reload", app.shortcuts())
	}
	app.activateSetting(settingRegex)
	app.clickBinding(margin+8, bindingButtons+8)
	app.loadHotkeys()
	app.bindOverlayKeys()
	if app.shortcuts() != (overlayHotkeys{}) || app.shortcutFor(vkF1+10) != nil {
		t.Fatal("expected all shortcuts unbound", app.shortcuts())
	}
	app.activateSetting(settingInsta)
	app.bindingKey(u.hwnd, vkF1+9)
	app.bindingKey(u.hwnd, 13)
	app.loadHotkeys()
	if app.shortcuts().Price.Key != 0 || app.shortcuts().Insta != before.Price {
		t.Fatal("could not move shortcut to instant price check", app.shortcuts())
	}
}

func TestCommandKeys(t *testing.T) {
	a := application{configDir: t.TempDir()}
	a.commands = loadCommandKeys(a.commandPath())
	if a.commands != (commandKeys{5, 6, 7, 8, 3}) {
		t.Fatal(a.commands)
	}
	a.bindCommands()
	for i, want := range []string{"/hideout", "/remaining", "/deaths", "/played", "/clear"} {
		key := vkF1 + uint32(a.commands[i]) - 1
		s := a.shortcutFor(key)
		if s != &a.commandShortcuts[i] || chatCommands[i] != want {
			t.Fatal(key, s, chatCommands[i])
		}
		// Avoid dependence on the state of the user's physical function keys.
		s.held = false
		for j, step := range []struct {
			flags                     uint32
			unmodified, consume, fire bool
		}{
			{0x10, true, false, false}, // injected event
			{0, false, false, false},   // e.g. Shift+F5
			{0, true, false, false},    // modifier released during repeat
			{0x80, true, false, false},
			{0, true, true, true},
			{0, true, true, false},
			{0x90, true, false, false}, // injected release cannot arm another command
			{0, true, true, false},
			{0x80, false, true, false},
			{0, true, true, true},
			{0x80, true, true, false},
		} {
			consume, fire := s.handle(&keyboardEvent{vk: key, flags: step.flags}, step.unmodified)
			if consume != step.consume || fire != step.fire {
				t.Fatal(want, j, consume, fire)
			}
		}
	}
	a.queuedShortcut.Key = 0x74
	a.dispatchShortcut(1, 0x74) // no active hook
	if a.queuedShortcut.Key == 0 {
		t.Fatal("accepted stale event")
	}
	a.unbind()
	if a.shortcutFor(0x74) != nil || a.queuedShortcut.Key != 0 {
		t.Fatal("command survived loss of focus")
	}
}

func TestChatDraftGuard(t *testing.T) {
	var a application
	for i, step := range []struct {
		vk, flags  uint32
		held, open bool
	}{
		{13, 0x20, false, false}, // Alt+Enter
		{13, 0, false, true},
		{13, 0, true, true}, // repeat
		{13, 0x80, false, true},
		{13, 0x10, false, true}, // injected Enter
		{27, 0, false, false},
		{13, 0, false, true},
		{13, 0, false, false},
	} {
		a.observeChatKey(&keyboardEvent{vk: step.vk, flags: step.flags}, step.held)
		if a.chat.guarded() != step.open {
			t.Fatal(i, a.chat)
		}
	}
}

func TestHideoutAfterTradeConfirmation(t *testing.T) {
	var a application
	const key = vkF1 + 4
	a.commandShortcuts[0].key = key
	// Enter in a game dialog is indistinguishable from opening chat.
	a.observeChatKey(&keyboardEvent{vk: 13}, false)
	cmd, match := a.shortcutAction(key, 0)
	if match || cmd != "" || a.hideoutSkipReason(key, 0, match) != hideoutChat {
		t.Fatal("expected chat warning without sending a command")
	}
	if a.hideoutSkipReason(vkF1+2, 0, false) != 0 || a.hideoutSkipReason(key, modCtrl, true) != 0 {
		t.Fatal("unrelated shortcut triggered hideout warning")
	}
	a.observeChatKey(&keyboardEvent{vk: vkEscape}, false)
	cmd, match = a.shortcutAction(key, 0)
	if !match || cmd != "/hideout" || a.hideoutSkipReason(key, 0, match) != 0 {
		t.Fatal("Esc should unblock the next hideout press")
	}
	a.pending = true
	if a.hideoutSkipReason(key, 0, match) != hideoutCopy {
		t.Fatal("missing clipboard diagnostic")
	}
	a.pending = false
	a.queuedShortcut.Key = key
	if a.hideoutSkipReason(key, 0, match) != hideoutQueued {
		t.Fatal("missing queue diagnostic")
	}
}

func TestHideoutAfterFocusChange(t *testing.T) {
	const game, browser, settings = 1, 2, 3
	const f5 = vkF1 + 4
	for _, tc := range []struct {
		name  string
		keys  []uint32
		draft bool
	}{
		{"trade dialog", []uint32{vkLAlt, vkTab, f5}, false},
		{"typing", []uint32{'A'}, true},
		{"paste", []uint32{0x11, 'V'}, true},
		{"history", []uint32{vkUp}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := application{game: game}
			a.settings.hwnd = settings
			a.commandShortcuts[0].key = f5
			a.observeChatKey(&keyboardEvent{vk: vkEnter}, false)
			for _, k := range tc.keys {
				a.observeChatKey(&keyboardEvent{vk: k}, false)
			}
			for _, h := range []uintptr{0, settings, game} {
				a.observeChatFocus(h)
				if !a.chat.guarded() {
					t.Fatal("lost guard on temporary focus change", h)
				}
			}
			a.observeChatFocus(browser)
			a.resumeChat(game)
			cmd, match := a.shortcutAction(f5, 0)
			if match == tc.draft || (cmd == "/hideout") != match {
				t.Fatal("unexpected hideout action", cmd, match)
			}
			a.observeChatKey(&keyboardEvent{vk: vkEscape}, false)
			if a.chat != chatClosed || a.chatWindow != 0 {
				t.Fatal("guard not cleared by cancellation")
			}
		})
	}
}

func TestChatAfterReturningToGame(t *testing.T) {
	const game, browser, otherGame, f5 = 1, 2, 3, vkF1 + 4
	for _, k := range []uint32{'A', 'V', vkUp, vkSpace} {
		a := application{game: game}
		a.commandShortcuts[0].key = f5
		a.customActions = map[chord]string{{Key: k}: "/help"}
		a.observeChatKey(&keyboardEvent{vk: vkEnter}, false)
		a.observeChatFocus(browser)
		a.resumeChat(game)
		if cmd, ok := a.shortcutAction(f5, 0); !ok || cmd != "/hideout" {
			t.Fatal("empty guard blocked hideout after switching back")
		}
		if _, ok := a.shortcutAction(k, 0); ok {
			t.Fatal("shortcut intercepted possible draft")
		}
		a.observeChatKey(&keyboardEvent{vk: k}, false)
		a.observeChatFocus(browser)
		a.resumeChat(game)
		if _, ok := a.shortcutAction(f5, 0); ok || a.chat != chatDraft {
			t.Fatal("typing after return did not protect draft")
		}
		a.resumeChat(otherGame)
		if _, ok := a.shortcutAction(f5, 0); !ok || a.chat != chatClosed || a.chatWindow != 0 {
			t.Fatal("guard leaked to another game window")
		}
	}
}

func TestPriceShortcutDoesNotCreateDraft(t *testing.T) {
	a := application{game: 1}
	a.observeChatKey(&keyboardEvent{vk: vkEnter}, false)
	shortcut := keyShortcut{key: 'D'}
	_, match := a.shortcutAction('D', modCtrl)
	if consume, trigger := shortcut.handle(&keyboardEvent{vk: 'D'}, match); !consume || !trigger {
		t.Fatal("price shortcut should be consumed")
	}
	a.pending = true
	a.observeChatKey(&keyboardEvent{vk: 'C', flags: 0x10}, false)
	a.pending = false
	a.observeChatFocus(2)
	a.resumeChat(1)
	if a.chat != chatUncertain {
		t.Fatal("price check created a draft")
	}
	a.observeChatKey(&keyboardEvent{vk: vkEscape}, false)
	a.observeChatKey(&keyboardEvent{vk: 'D'}, false)
	if a.chat != chatClosed {
		t.Fatal("Esc did not end draft tracking")
	}
}

func TestCommandInput(t *testing.T) {
	// Inspect the exact batch without injecting anything into the desktop.
	for _, cmd := range chatCommands {
		keys := commandInput(cmd)
		if len(keys) != 8+2*len(cmd) {
			t.Fatal(cmd, len(keys))
		}
		for i, vk := range []uint16{13, 13, 0x11, 'A', 'A', 0x11, 13, 13} {
			j := i
			if i >= 6 {
				j += 2 * len(cmd)
			}
			up := i == 1 || i == 4 || i == 5 || i == 7
			if keys[j].kind != 1 || keys[j].vk != vk || (keys[j].flags == 2) != up {
				t.Fatal(cmd, j, keys[j])
			}
		}
		for i, c := range cmd {
			down := keys[6+2*i]
			up := keys[7+2*i]
			if down != (keyInput{kind: 1, scan: uint16(c), flags: 4}) || up != (keyInput{kind: 1, scan: uint16(c), flags: 6}) {
				t.Fatal(cmd, i, down, up)
			}
		}
	}
}

func TestCommandMenu(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := application{configDir: t.TempDir(), commands: commandKeys{5, 6, 7, 8, 3}}
	a.openList(settingChat, -1)
	for i, k := range a.commands {
		a.openList(settingChat, i)
		choices := a.settings.list.choices
		if len(choices) != commandChoices {
			t.Fatal(i, len(choices))
		}
		for j, c := range choices {
			if c.id != uintptr(firstCommand+i*commandChoices+j) || c.selected != (int(k) == j) || c.disabled == a.commands.available(i, uint8(j)) {
				t.Fatal(i, j, c)
			}
		}
	}
	a.selectCommand(firstCommand + 6) // F6 already in use
	a.selectCommand(endCommands)      // first league
	if a.commands != (commandKeys{5, 6, 7, 8, 3}) {
		t.Fatal(a.commands)
	}
	a.selectCommand(firstCommand)                       // disable /hideout
	a.selectCommand(firstCommand + commandChoices + 12) // F12 for /remaining
	if got := loadCommandKeys(a.commandPath()); got != (commandKeys{0, 12, 7, 8, 3}) {
		t.Fatal(got)
	}
	a.bindCommands()
	if a.shortcutFor(0x74) != nil || a.shortcutFor(0x75) != nil || a.shortcutFor(0x7b) != &a.commandShortcuts[1] {
		t.Fatal("wrong mapping after edit")
	}
	for _, raw := range []string{"[]", "[1,1,7,8]", "[13,6,7,8]", "[5,6,7,8,9,10]", "invalid"} {
		if err := os.WriteFile(a.commandPath(), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if got := loadCommandKeys(a.commandPath()); got != (commandKeys{}) {
			t.Fatal(raw, got)
		}
	}
}
