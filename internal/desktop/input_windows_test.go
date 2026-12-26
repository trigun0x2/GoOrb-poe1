package desktop

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"golang.org/x/sys/windows"
)

func TestClipboardRetry(t *testing.T) {
	now := time.Now()
	deadline := now.Add(850 * time.Millisecond)
	for _, err := range []error{errNoCopy, errClipboardBusy, errClipboardChanged} {
		if !retryClipboard(err, now, deadline) || retryClipboard(err, deadline, deadline) || retryClipboard(err, deadline.Add(time.Millisecond), deadline) {
			t.Errorf("incorrect retry window for %v", err)
		}
		if clipboardMessage(err, item.English) == clipboardMessage(err, item.Russian) {
			t.Errorf("missing localized error for %v", err)
		}
	}
	if retryClipboard(nil, now, deadline) || retryClipboard(os.ErrInvalid, now, deadline) {
		t.Fatal("success and invalid data must end the current copy")
	}
}

// Exercise the native CF_UNICODETEXT path with private HGLOBALs only.
// The tests never open or modify the user's clipboard.
func TestCopiedItemText(t *testing.T) {
	for _, tc := range []struct {
		name, text, base string
	}{
		{"ring", strings.ReplaceAll(item.Example, "\n", "\r\n"), "Ruby Ring"},
		{"unrelated text", "Some copied text", ""},
		{"incomplete item", "Item Class: Rings\r\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := windows.StringToUTF16(tc.text)
			size := uintptr(len(data)) * unsafe.Sizeof(data[0])
			mem, _, err := kernel.NewProc("GlobalAlloc").Call(2, size) // GMEM_MOVEABLE
			if mem == 0 {
				t.Fatal(err)
			}
			defer kernel.NewProc("GlobalFree").Call(mem)
			p, _, err := globalLock.Call(mem)
			if p == 0 {
				t.Fatal(err)
			}
			moveMemory.Call(p, uintptr(unsafe.Pointer(&data[0])), size)
			globalUnlock.Call(mem)

			text, err := unicodeText(mem, 131074, item.English)
			if err != nil || text != tc.text {
				t.Fatal("UTF-16 decode failed", err)
			}
			got, err := item.Parse(text)
			if (err == nil) != (tc.base != "") || got.Base != tc.base {
				t.Fatalf("base %q, err %v", got.Base, err)
			}
		})
	}
}

func TestGameClients(t *testing.T) {
	for _, tc := range []struct {
		path, title string
		native      bool
		want        clientState
	}{
		{`D:\Games\PathOfExile.exe`, "Path of Exile", true, clientRecognized},
		{`D:\Games\PathOfExile.exe`, "  Path of Exile (Vulkan)  ", true, clientRecognized},
		{`D:\Grinding Gear Games\Path of Exile\PathOfExile.exe`, "", true, clientRecognized},
		{`D:\PoE\bin\PathOfExile_x64.exe`, "Path of Exile", true, clientRecognized},
		{"PathOfExileSteam.exe", "Path of Exile", false, clientRecognized},
		{"PathOfExile_x64Steam.exe", "PATH OF EXILE - DX12", true, clientRecognized},
		{"PathOfExileEGS.exe", "Path of Exile", true, clientRecognized},
		{"PathOfExile_x64EGS.exe", "Path of Exile", true, clientRecognized},
		{"PathOfExile2.exe", "", true, clientWaiting},
		{"PathOfExile2Steam.exe", "", true, clientWaiting},
		{"PathOfExile_x64_KG.exe", "패스 오브 엑자일", true, clientRecognized},
		{"PathOfExileTencent.exe", "流放之路", true, clientRecognized},
		{`D:\Games\Path of Exile 2\PathOfExile.exe`, "Path of Exile", true, clientWaiting},
		{"PathOfExile.exe", "Path of Exile 2", true, clientUnconfirmed},
		{`D:\PoE2\PathOfExileSteam.exe`, "Path of Exile 2", true, clientWaiting},
		{"PathOfExile.exe", "Path of Exiled", true, clientUnconfirmed},
		{"PathOfExile.exe", "", false, clientWaiting},
		{"PathOfExileLauncher.exe", "Path of Exile", true, clientWaiting},
		{"PathOfExile.exe.bak", "Path of Exile", true, clientWaiting},
		{"chrome.exe", "Path of Exile", false, clientWaiting},
		{"notepad.exe", "Path of Exile", true, clientWaiting},
	} {
		c := identifyClient(tc.path, tc.native, gameTitle(tc.title))
		if c.state != tc.want {
			t.Errorf("%s %q got %v, want %v", tc.path, tc.title, c, tc.want)
		}
		if strings.Contains(c.label(item.English), "\\") {
			t.Fatal("diagnostics exposed client path")
		}
	}
}

func TestAdminWarning(t *testing.T) {
	for _, tc := range []struct {
		lang                        item.Language
		title, game, restart, goorb string
	}{
		{item.English, "Hotkeys", "PoE is running as administrator", "without administrator privileges", "GoOrb.exe as administrator"},
		{item.Russian, "Горячие клавиши", "PoE запущена от имени администратора", "без прав администратора", "GoOrb.exe от имени администратора"},
	} {
		a := application{clientLanguage: tc.lang}
		title, body := a.adminWarning()
		if !strings.Contains(title, tc.title) || !strings.Contains(body, tc.game) || !strings.Contains(body, tc.restart) || !strings.Contains(body, tc.goorb) {
			t.Fatal(title, body)
		}
		if len(windows.StringToUTF16(title)) > len(a.tray.title) || len(windows.StringToUTF16(body)) > len(a.tray.info) {
			t.Fatal("notification would be clipped", tc.lang)
		}
	}
}

func TestClientStatusSurvivesTrayFocus(t *testing.T) {
	a := application{}
	elevated := clientCheck{"PathOfExile.exe", clientElevated}
	if !a.recordClient(elevated) || a.recordClient(elevated) || a.recordClient(clientCheck{}) || a.recordClient(elevated) {
		t.Fatal("expected one warning across repeated polls and focus changes")
	}
	if a.lastClient.state != clientElevated || !strings.Contains(a.lastClient.label(item.Russian), "администратора") {
		t.Fatal(a.lastClient)
	}
	a.recordClient(clientCheck{elevated.exe, clientReady})
	if !a.recordClient(elevated) {
		t.Fatal("a new privilege mismatch should warn again")
	}
}

func TestInspectAlt(t *testing.T) {
	for _, key := range []uint32{vkAlt, vkLAlt, vkRAlt} {
		if held, ok := inspectAlt(&keyboardEvent{vk: key, flags: 0x20}); !ok || held != 1 {
			t.Fatal("Alt press ignored", key)
		}
		if _, ok := inspectAlt(&keyboardEvent{vk: key, flags: 0x10}); ok {
			t.Fatal("injected Alt affected inspection")
		}
	}
	if held, ok := inspectAlt(&keyboardEvent{vk: vkAlt, flags: 0x80}); !ok || held != 0 {
		t.Fatal("Alt release ignored")
	}
	if _, ok := inspectAlt(&keyboardEvent{vk: 'D', flags: 0x20}); ok {
		t.Fatal("unrelated key affected inspection")
	}
}

func TestPriceShortcut(t *testing.T) {
	const up, injected = 0x80, 0x10
	type step struct {
		key                        uint32
		flags                      uint32
		ctrlOnly, consume, trigger bool
	}
	for _, tc := range []struct {
		name  string
		key   uint32
		steps []step
	}{
		{"release Ctrl first", 'D', []step{
			{'D', 0, true, true, true},
			{'D', 0, true, true, false},
			{'D', 0, false, true, false},
			{'D', up, false, true, false},
			{'D', 0, false, false, false},
			{'D', up, false, false, false},
		}},
		{"movement started before Ctrl", 'D', []step{
			{'D', 0, false, false, false},
			{'D', 0, true, false, false},
			{'D', up, true, false, false},
			{'D', 0, true, true, true},
			{'D', up, true, true, false},
		}},
		{"two checks while holding Ctrl", 'D', []step{
			{'D', 0, true, true, true},
			{'C', injected, true, false, false},
			{'C', injected | up, true, false, false},
			{'D', up, true, true, false},
			{'D', 0, true, true, true},
			{'D', up, true, true, false},
		}},
		{"configured key and unrelated input", 'Q', []step{
			{'D', 0, true, false, false},
			{'Q', injected, true, false, false},
			{'Q', 0, true, true, true},
			{'Q', up | injected, true, false, false},
			{'Q', up, false, true, false},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := keyShortcut{key: tc.key}
			for i, step := range tc.steps {
				consume, trigger := s.handle(&keyboardEvent{vk: step.key, flags: step.flags}, step.ctrlOnly)
				if consume != step.consume || trigger != step.trigger {
					t.Fatalf("step %d: consume=%v trigger=%v, want %v %v", i, consume, trigger, step.consume, step.trigger)
				}
			}
			if s.held || s.consumed {
				t.Fatal("key remained held")
			}
		})
	}
}

func TestUnbindCancelsQueuedCheck(t *testing.T) {
	a := application{shortcut: keyShortcut{key: 'D', held: true, consumed: true}, queuedShortcut: chord{'D', modCtrl}}
	a.unbind()
	if a.queuedShortcut.Key != 0 || a.shortcut != (keyShortcut{}) {
		t.Fatal("shortcut state survived focus change")
	}
}

func TestRegexCtrlR(t *testing.T) {
	a := application{configDir: t.TempDir()}
	if err := os.WriteFile(a.hotkeyPath(), []byte(`{"priceCheck":{"key":68,"mods":1},"regex":{"key":82,"mods":1}}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.loadHotkeys()
	a.bindOverlayKeys()
	s := a.shortcutFor('R')
	if s == nil || s != &a.stashShortcut || a.shortcutFor(0x20) != nil {
		t.Fatal("Ctrl+R not installed", a.shortcuts())
	}
	s.held = false
	// Chat state inferred from Enter can outlive a chat closed with the mouse.
	a.observeChatKey(&keyboardEvent{vk: 13}, false)
	if _, ok := a.shortcutAction('R', 0); ok {
		t.Fatal("plain R was intercepted")
	}
	cmd, match := a.shortcutAction('R', modCtrl)
	if consume, fire := s.handle(&keyboardEvent{vk: 'R'}, match); !consume || !fire || cmd != "" {
		t.Fatal("Ctrl+R failed to open the regex picker while chat state was stale")
	}
	if consume, fire := s.handle(&keyboardEvent{vk: 'R'}, match); !consume || fire {
		t.Fatal("key repeat would immediately close the picker")
	}
	if consume, fire := s.handle(&keyboardEvent{vk: 'R', flags: 0x80}, false); !consume || fire {
		t.Fatal("missing matching keyup")
	}
	if !a.chat.guarded() {
		t.Fatal("opening the picker must preserve chat input protection")
	}
	a.ui.stash = &stashPanel{}
	a.applyStash(stashEntry{Regex: "ring"})
	if !strings.Contains(a.ui.stash.err, "Esc") {
		t.Fatal("expected chat recovery hint", a.ui.stash.err)
	}
	a.hotkeys = &overlayHotkeys{Regex: chord{Key: 'R'}}
	if _, ok := a.shortcutAction('R', 0); ok {
		t.Fatal("a printable shortcut must not interrupt typing in chat")
	}
}

func TestBoundRegexShortcut(t *testing.T) {
	bound := chord{'R', modCtrl}
	a := application{configDir: t.TempDir(), hotkeys: &overlayHotkeys{Bound: bound}, game: 1, keyHook: 1}
	a.bindOverlayKeys()
	if s := a.shortcutFor('R'); s != &a.boundShortcut {
		t.Fatal("bound regex shortcut not installed")
	}
	if cmd, ok := a.shortcutAction('R', modCtrl); !ok || cmd != "" {
		t.Fatal("bound regex shortcut ignored")
	}
	if _, ok := a.shortcutAction('R', 0); ok {
		t.Fatal("plain R was intercepted")
	}
	// The search text must never land in an open chat, even with Ctrl held.
	for _, state := range []chatState{chatOpened, chatDraft, chatUncertain} {
		a.chat = state
		if _, ok := a.shortcutAction('R', modCtrl); ok {
			t.Fatal("bound regex during chat", state)
		}
	}
	a.unbind()
	if a.boundShortcut != (keyShortcut{}) {
		t.Fatal("bound shortcut survived focus change")
	}
}

func TestNativeShortcut(t *testing.T) {
	if os.Getenv("GOORB_UI_TEST") != "1" {
		t.Skip("requires interactive desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// No game is selected and no keys are generated.
	app = application{cfg: config.Config{Hotkey: "CTRL+D"}, commands: commandKeys{5, 6, 7, 8}}
	if err := app.bindShortcut(); err != nil {
		t.Fatal(err)
	}
	defer app.unbind()
	if app.keyHook == 0 || app.shortcut.key != 'D' || app.shortcutFor(0x20) != &app.stashShortcut || app.shortcutFor(0x74) != &app.commandShortcuts[0] || app.shortcutFor(0x77) != &app.commandShortcuts[3] {
		t.Fatal("shortcut not installed")
	}
}
