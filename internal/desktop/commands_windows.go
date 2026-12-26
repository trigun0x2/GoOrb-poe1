package desktop

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"unicode/utf16"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/localfile"
)

// Keep the order of the four original entries in commands.json.
var chatCommands = [...]string{"/hideout", "/remaining", "/deaths", "/played", "/clear"}

const (
	vkF1              = 0x70
	commandChoices    = 13 // Off, F1 through F12
	firstCommand      = 10
	endCommands       = uintptr(firstCommand + len(chatCommands)*commandChoices)
	customCommandMenu = 10000
)

type commandKeys [len(chatCommands)]uint8

func (a *application) commandPath() string {
	return filepath.Join(a.configDir, "commands.json")
}

func loadCommandKeys(path string) commandKeys {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return commandKeys{5, 6, 7, 8, 3}
	}
	var keys []uint8
	if err != nil || json.Unmarshal(data, &keys) != nil || len(keys) != 4 && len(keys) != len(chatCommands) {
		slog.Warn("cannot load commands.json, chat shortcuts disabled")
		return commandKeys{}
	}
	var bindings commandKeys
	copy(bindings[:], keys)
	if len(keys) == 4 && bindings.available(4, 3) {
		bindings[4] = 3
	}
	for i, k := range bindings {
		if !bindings.available(i, k) {
			slog.Warn("invalid commands.json, chat shortcuts disabled")
			return commandKeys{}
		}
	}
	return bindings
}

func (a *application) bindCommands() {
	for i, k := range a.commands {
		var s keyShortcut
		if k != 0 {
			s.key = vkF1 + uint32(k) - 1
			s.held = pressed(uintptr(s.key))
		}
		a.commandShortcuts[i] = s
	}
	a.customKeys = make(map[uint32]*keyShortcut)
	a.customActions = make(map[chord]string)
	for _, b := range a.custom {
		a.customKeys[b.Key] = &keyShortcut{key: b.Key, held: pressed(uintptr(b.Key))}
		a.customActions[b.chord] = b.Command
	}
}

// Use Unicode packets so a Russian keyboard layout still types the literal
// command. Send the entire sequence together without touching the clipboard.
func commandInput(command string) []keyInput {
	const keyUp = 2
	keys := []keyInput{
		{kind: 1, vk: 13}, {kind: 1, vk: 13, flags: keyUp},
		// Select any channel prefix inserted when chat opens.
		{kind: 1, vk: 0x11}, {kind: 1, vk: 'A'},
		{kind: 1, vk: 'A', flags: keyUp}, {kind: 1, vk: 0x11, flags: keyUp},
	}
	keys = appendText(keys, command)
	return append(keys, keyInput{kind: 1, vk: 13}, keyInput{kind: 1, vk: 13, flags: keyUp})
}

func appendText(keys []keyInput, text string) []keyInput {
	const keyUp, unicode = 2, 4
	for _, c := range utf16.Encode([]rune(text)) {
		keys = append(keys, keyInput{kind: 1, scan: c, flags: unicode},
			keyInput{kind: 1, scan: c, flags: unicode | keyUp})
	}
	return keys
}

type chatState uint8

const (
	chatClosed chatState = iota
	chatOpened
	chatUncertain // returned from another app after Enter without any editing
	chatDraft
)

func (s chatState) guarded() bool { return s == chatOpened || s == chatDraft }

// Only observe keys passed to the game. Never retain text or individual keys.
func (a *application) observeChatKey(event *keyboardEvent, held bool) {
	const injected, alt, keyUp = 0x10, 0x20, 0x80
	if event.flags&keyUp != 0 || event.flags&injected != 0 && a.pending && event.vk == 'C' {
		return
	}
	if event.vk != vkEnter && event.vk != vkEscape {
		switch k := event.vk; {
		case k == vkTab, k == vkShift, k == 0x11, k == vkAlt, k >= 0xa0 && k <= 0xa5,
			k == 0x5b, k == 0x5c, k >= vkF1 && k < vkF1+12:
			return // modifiers, focus navigation and function keys
		}
		if a.chat == chatOpened || a.chat == chatUncertain {
			if a.chat == chatUncertain && a.hwnd != 0 {
				postMessage.Call(a.hwnd, wmChatGuard, 1, 2)
			}
			a.chat = chatDraft
		}
		return
	}
	if held || event.flags&(injected|alt) != 0 {
		return
	}
	open := event.vk == vkEnter && !a.chat.guarded()
	if !open && a.chat == chatClosed {
		return
	}
	a.chat, a.chatWindow = chatClosed, 0
	if open {
		a.chat, a.chatWindow = chatOpened, a.game
	}
	// Log on the message loop, outside the low-level keyboard hook.
	if a.hwnd != 0 {
		var state, cancelled uintptr
		if open {
			state = 1
		} else if event.vk == vkEscape {
			cancelled = 1
		}
		postMessage.Call(a.hwnd, wmChatGuard, state, cancelled)
	}
}

func (a *application) observeChatFocus(h uintptr) {
	// A temporary NULL foreground or a GoOrb panel is not a switch to another app.
	if a.chat != chatOpened || h == 0 || h == a.chatWindow || h == a.hwnd ||
		h == a.settings.hwnd || a.pins[h] != nil {
		return
	}
	a.chat = chatUncertain
	slog.Info("chat guard", "active", false, "reason", "focus left game")
}

func (a *application) resumeChat(h uintptr) {
	if a.chatWindow != 0 && a.chatWindow != h {
		a.chat, a.chatWindow = chatClosed, 0
		slog.Info("chat guard", "active", false, "reason", "different game window")
	} else if a.chat == chatDraft {
		slog.Info("chat guard", "active", true, "reason", "possible draft on game focus")
	}
}

type hideoutSkip uintptr

const (
	hideoutChat hideoutSkip = iota + 1
	hideoutCopy
	hideoutQueued
	hideoutModifiers
)

func (s hideoutSkip) String() string {
	switch s {
	case hideoutChat:
		return "chat guard"
	case hideoutCopy:
		return "item copy pending"
	case hideoutQueued:
		return "shortcut pending"
	case hideoutModifiers:
		return "modifiers held"
	}
	return "unknown"
}

func (a *application) hideoutSkipReason(key uint32, mods uint8, matched bool) hideoutSkip {
	if key == 0 || a.commandShortcuts[0].key != key {
		return 0
	}
	switch {
	case mods != 0:
		if !matched {
			return hideoutModifiers
		}
	case a.chat.guarded():
		return hideoutChat
	case a.pending:
		return hideoutCopy
	case a.queuedShortcut.Key != 0:
		return hideoutQueued
	}
	return 0
}

func (a *application) sendCommand(command string) {
	game := a.game
	if game == 0 || a.demo || a.pending || a.chat.guarded() || a.ui.edit != 0 || foreground() != game || !isGame(game) {
		return
	}
	keys := commandInput(command)
	if a.game != game || activeModifiers() != 0 || pressed(13) || foreground() != game {
		return
	}
	// The command's own injected text is not a user draft.
	a.chat, a.chatWindow = chatClosed, 0
	if n, _, err := sendInput.Call(uintptr(len(keys)), uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0])); n != uintptr(len(keys)) {
		a.chat, a.chatWindow = chatDraft, game
		a.recordClient(clientCheck{a.lastClient.exe, clientBlocked})
		slog.Warn("chat shortcut blocked", "sent", n, "error", err)
		a.showError(a.language().Text("Chat command blocked • Check game privileges", "Команда заблокирована • Проверь права игры"))
		return
	}
	if command == "/hideout" {
		slog.Info("hideout shortcut delivered to Windows")
	}
}

func (keys commandKeys) available(index int, key uint8) bool {
	if key >= commandChoices {
		return false
	}
	for i, k := range keys {
		if i != index && key != 0 && k == key {
			return false
		}
	}
	return true
}

func (a *application) commandAvailable(index int, key uint8) bool {
	if key == 0 {
		return true
	}
	c := chord{Key: vkF1 + uint32(key) - 1}
	if keys := a.shortcuts(); keys.priceCheck(c) || c == keys.Regex || c == keys.Bound {
		return false
	}
	for _, b := range a.custom {
		if b.chord == c {
			return false
		}
	}
	return a.commands.available(index, key)
}

func (a *application) selectCommand(id uintptr) {
	if id < firstCommand || id >= endCommands {
		return
	}
	i, k := (id-firstCommand)/commandChoices, uint8((id-firstCommand)%commandChoices)
	if a.commands[i] == k || !a.commandAvailable(int(i), k) {
		return
	}
	next := a.commands
	next[i] = k
	if err := localfile.WriteJSON(a.commandPath(), next); err != nil {
		slog.Warn("chat shortcut not saved", "error", err)
		showMessage("GoOrb", a.language().Text("Could not save chat shortcuts.", "Не удалось сохранить клавиши команд."), 0x30)
		return
	}
	a.commands = next
	if a.keyHook != 0 {
		a.clearQueuedShortcut()
		a.bindCommands()
	}
}
