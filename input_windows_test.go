package main

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"golang.org/x/sys/windows"
)

// Exercise the native CF_UNICODETEXT path with private HGLOBALs only.
// The tests never open or modify the user's clipboard.
func TestCopiedItemText(t *testing.T) {
	for _, tc := range []struct {
		name, text, base string
	}{
		{"ring", strings.ReplaceAll(example, "\n", "\r\n"), "Ruby Ring"},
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
	a := application{shortcut: keyShortcut{key: 'D', held: true, consumed: true}, queuedKey: 'D'}
	a.unbind()
	if a.queuedKey != 0 || a.shortcut != (keyShortcut{}) {
		t.Fatal("shortcut state survived focus change")
	}
}

func TestNativeShortcut(t *testing.T) {
	if os.Getenv("GOORB_UI_TEST") != "1" {
		t.Skip("requires interactive desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// No game is selected and no keys are generated.
	app = application{cfg: config{Hotkey: "CTRL+D"}, commands: commandKeys{5, 6, 7, 8}}
	if err := app.bindShortcut(); err != nil {
		t.Fatal(err)
	}
	defer app.unbind()
	if app.keyHook == 0 || app.shortcut.key != 'D' || app.shortcutFor(0x74) != &app.commandShortcuts[0] || app.shortcutFor(0x77) != &app.commandShortcuts[3] {
		t.Fatal("shortcut not installed")
	}
}
