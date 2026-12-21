package desktop

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestSellerLabels(t *testing.T) {
	a := application{clientLanguage: item.Russian}
	pin := application{parent: &a}
	s, err := sellerNames("  Мой#0123 ", "Friend#4444\r\n\r\n мой#0123\nДруг\n FRIEND#4444 ", " Rival#0001\nRIVAL#0001\nмой#0123 ")
	if err != nil || !slices.Equal(s.Friends, []string{"Friend#4444", "Друг"}) || !slices.Equal(s.Enemies, []string{"Rival#0001"}) {
		t.Fatal(s)
	}
	a.sellers = s
	for _, tc := range []struct {
		name, label string
		color       uintptr
	}{
		{"МОЙ#0123", "Вы", gold},
		{"friend#4444", "Друг", listingBlue},
		{"друг", "Друг", listingBlue},
		{"rival#0001", "Враг", red},
		{"rival#0002", "", white},
		{"Друг#1234", "", white},
		{"Мой#0124", "", white},
		{"Мой", "", white},
		{"NotFriend#4444", "", white},
		{"", "", white},
	} {
		if label, color := a.sellerLabel(tc.name); label != tc.label || color != tc.color {
			t.Errorf("%q: %q, %x", tc.name, label, color)
		}
	}
	if label, color := pin.sellerLabel("Мой#0123"); label != "You" || color != gold {
		t.Fatal(label, color)
	}
	if label, color := pin.sellerLabel("Друг"); label != "Friend" || color != listingBlue {
		t.Fatal(label, color)
	}
	if label, color := pin.sellerLabel("RIVAL#0001"); label != "Enemy" || color != red {
		t.Fatal(label, color)
	}
	for _, invalid := range []string{"A\tB", strings.Repeat("x", 129), strings.Repeat("a\n", 2048)} {
		if _, err := sellerNames("", "", invalid); err == nil {
			t.Fatal("invalid list accepted")
		}
	}
}

func TestSellerEditor(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(h)
	a := application{hwnd: h, configDir: t.TempDir()}
	a.settings.hwnd = h
	a.settings.canvas.init(96)
	defer a.settings.canvas.release()
	if !a.loadSellers() {
		t.Fatal("first run")
	}
	if err := os.WriteFile(a.sellerPath(), []byte(`{"self":"Old","friends":["Bob"]}`), 0600); err != nil || !a.loadSellers() || a.sellers.Self != "Old" || !slices.Equal(a.sellers.Friends, []string{"Bob"}) || len(a.sellers.Enemies) != 0 {
		t.Fatal("could not load pre-enemy settings", err)
	}
	edit := func(self, friends, enemies string) {
		a.settings.sellerEditor = &sellerEditor{}
		if !a.createSellerFields(self, friends, enemies) {
			t.Fatal("seller editor unavailable")
		}
	}
	edit("Me#0001", "Иван#1234\r\nAnna#5678", "Rival#1234")
	a.settingsPointer(point{settingsAction + 5, sellerButtons + 5}, true)
	restart := application{configDir: a.configDir}
	if a.ui.visible || a.settings.sellerEditor != nil || !restart.loadSellers() || restart.sellers.Self != "Me#0001" ||
		!slices.Equal(restart.sellers.Friends, []string{"Иван#1234", "Anna#5678"}) || !slices.Equal(restart.sellers.Enemies, []string{"Rival#1234"}) {
		t.Fatal("save or reload", restart.sellers)
	}
	edit("", "Anna", "anna")
	a.saveSellers()
	if a.settings.sellerEditor == nil || a.settings.sellerEditor.err == "" {
		t.Fatal("conflicting accounts accepted")
	}
	a.sellerKey(a.settings.sellerEditor.enemies, vkEscape)
	if !restart.loadSellers() || restart.sellers.Self != "Me#0001" {
		t.Fatal("cancel changed settings")
	}
	edit("", "", "")
	a.saveSellers()
	if !restart.loadSellers() || restart.sellers.Self != "" || len(restart.sellers.Friends) != 0 || len(restart.sellers.Enemies) != 0 {
		t.Fatal("clear failed")
	}
	if err := os.WriteFile(a.sellerPath(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if restart.loadSellers() {
		t.Fatal("broken settings accepted")
	}
}
