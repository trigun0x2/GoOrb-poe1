package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCommandKeys(t *testing.T) {
	a := application{leaguePath: filepath.Join(t.TempDir(), "leagues.json")}
	a.commands = loadCommandKeys(a.commandPath())
	if a.commands != (commandKeys{5, 6, 7, 8}) {
		t.Fatal(a.commands)
	}
	a.bindCommands()
	for i, want := range []string{"/hideout", "/remaining", "/deaths", "/played"} {
		key := uint32(0x74 + i)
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
	a.queuedKey = 0x74
	a.dispatchShortcut(1, 0x74) // no active hook
	if a.queuedKey == 0 {
		t.Fatal("accepted stale event")
	}
	a.unbind()
	if a.shortcutFor(0x74) != nil || a.queuedKey != 0 {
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
		if a.chatLikelyOpen != step.open {
			t.Fatal(i, a.chatLikelyOpen)
		}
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

func TestCommandTray(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := application{leaguePath: filepath.Join(t.TempDir(), "leagues.json"), commands: commandKeys{5, 6, 7, 8}}
	root, _, err := createMenu.Call()
	if root == 0 {
		t.Fatal(err)
	}
	defer destroyMenu.Call(root)
	a.addCommandMenu(root)
	sub := user.NewProc("GetSubMenu")
	cmds, _, _ := sub.Call(root, 0)
	if cmds == 0 {
		t.Fatal("missing chat menu")
	}
	for i, k := range a.commands {
		choices, _, _ := sub.Call(cmds, uintptr(i+1))
		n, _, _ := user.NewProc("GetMenuItemCount").Call(choices)
		if n != commandChoices {
			t.Fatal(i, n)
		}
		for j := uintptr(0); j < n; j++ {
			id, _, _ := user.NewProc("GetMenuItemID").Call(choices, j)
			flags, _, _ := user.NewProc("GetMenuState").Call(choices, j, 0x400)
			if id != firstCommand+uintptr(i)*commandChoices+j || (flags&8 != 0) != (j == uintptr(k)) || (flags&1 == 0) != a.commands.available(i, uint8(j)) {
				t.Fatal(i, j, id, flags)
			}
		}
	}
	a.selectCommand(firstCommand + 6) // F6 already in use
	a.selectCommand(endCommands)      // first league
	if a.commands != (commandKeys{5, 6, 7, 8}) {
		t.Fatal(a.commands)
	}
	a.selectCommand(firstCommand)                       // disable /hideout
	a.selectCommand(firstCommand + commandChoices + 12) // F12 for /remaining
	if got := loadCommandKeys(a.commandPath()); got != (commandKeys{0, 12, 7, 8}) {
		t.Fatal(got)
	}
	a.bindCommands()
	if a.shortcutFor(0x74) != nil || a.shortcutFor(0x75) != nil || a.shortcutFor(0x7b) != &a.commandShortcuts[1] {
		t.Fatal("wrong mapping after edit")
	}
	for _, raw := range []string{"[]", "[1,1,7,8]", "[13,6,7,8]", "[5,6,7,8,9]", "invalid"} {
		if err := os.WriteFile(a.commandPath(), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if got := loadCommandKeys(a.commandPath()); got != (commandKeys{}) {
			t.Fatal(raw, got)
		}
	}
}
