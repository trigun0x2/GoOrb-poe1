package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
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
	return filepath.Join(filepath.Dir(a.leaguePath), "commands.json")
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

// Avoid submitting a draft when the user opened chat with Enter. This is
// best effort: mouse-opened chat isn't visible to the keyboard hook.
func (a *application) observeChatKey(event *keyboardEvent, held bool) {
	const injected, alt, keyUp = 0x10, 0x20, 0x80
	if held || event.flags&(injected|alt|keyUp) != 0 {
		return
	}
	switch event.vk {
	case 13:
		a.chatLikelyOpen = !a.chatLikelyOpen
	case 27:
		a.chatLikelyOpen = false
	}
}

func (a *application) sendCommand(command string) {
	game := a.game
	if game == 0 || a.demo || a.pending || a.chatLikelyOpen || a.ui.edit != 0 || foreground() != game || !isGame(game) {
		return
	}
	keys := commandInput(command)
	if a.game != game || activeModifiers() != 0 || pressed(13) || foreground() != game {
		return
	}
	if n, _, err := sendInput.Call(uintptr(len(keys)), uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0])); n != uintptr(len(keys)) {
		a.recordClient(clientCheck{a.lastClient.exe, clientBlocked})
		slog.Warn("chat shortcut blocked", "sent", n, "error", err)
		a.showError(a.language().Text("Chat command blocked • Check game privileges", "Команда заблокирована • Проверь права игры"))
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
	for _, b := range a.custom {
		if b.Mods == 0 && b.Key == vkF1+uint32(key)-1 {
			return false
		}
	}
	return a.commands.available(index, key)
}

func (a *application) addCommandMenu(parent uintptr) {
	tr := a.language().Text
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	// DestroyMenu on the owner releases all attached submenus recursively.
	if !addMenuItem(parent, 0x10, menu, tr("Chat commands", "Команды чата")) {
		destroyMenu.Call(menu)
		return
	}
	addMenuItem(menu, 1, 0, tr("Use with chat closed", "Нажимай при закрытом чате"))
	label := func(k uint8) string {
		if k == 0 {
			return tr("Off", "Выкл.")
		}
		return fmt.Sprintf("F%d", k)
	}
	for i, cmd := range chatCommands {
		sub, _, _ := createMenu.Call()
		if sub == 0 {
			continue
		}
		if !addMenuItem(menu, 0x10, sub, cmd+"\t"+label(a.commands[i])) {
			destroyMenu.Call(sub)
			continue
		}
		for k := uint8(0); k < commandChoices; k++ {
			var flags uintptr
			if a.commands[i] == k {
				flags = 8
			} else if !a.commandAvailable(i, k) {
				flags = 1
			}
			addMenuItem(sub, flags, uintptr(firstCommand+i*commandChoices+int(k)), label(k))
		}
	}
	addMenuItem(menu, 0x800, 0, "")
	if a.customInvalid {
		addMenuItem(menu, 1, 0, tr("Check bindings.json", "Проверь bindings.json"))
		return
	}
	for i, b := range a.custom {
		addMenuItem(menu, 0, customCommandMenu+1+uintptr(i), b.Command+"\t"+b.chord.String())
	}
	addMenuItem(menu, 0, customCommandMenu, tr("+ Add command…", "+ Добавить команду…"))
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
	if err := saveJSON(a.commandPath(), next); err != nil {
		slog.Warn("chat shortcut not saved", "error", err)
		windows.MessageBox(0, wide(a.language().Text("Could not save chat shortcuts.", "Не удалось сохранить клавиши команд.")), wide("GoOrb"), 0x30)
		return
	}
	a.commands = next
	if a.keyHook != 0 {
		a.clearQueuedCommand()
		a.bindCommands()
	}
}
