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
	s, ok := sellerNames("  Мой#0123 ", "Friend#4444\r\n\r\n мой#0123\nДруг\n FRIEND#4444 ")
	if !ok || !slices.Equal(s.Friends, []string{"Friend#4444", "Друг"}) {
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
	for _, invalid := range []string{"A\tB", strings.Repeat("x", 129), strings.Repeat("a\n", 2048)} {
		if _, ok := sellerNames("", invalid); ok {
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
	defer a.ui.release()
	if !a.loadSellers() {
		t.Fatal("first run")
	}
	edit := func(self, friends string) {
		a.ui.sellerEditor = &sellerEditor{}
		a.ui.layout(point{}, rect{Right: 1920, Bottom: 1080}, 96)
		a.ui.visible = true
		if !a.createSellerFields(self, friends) || a.ui.height() != sellerHeight {
			t.Fatal("seller editor unavailable")
		}
	}
	edit("Me#0001", "Иван#1234\r\nAnna#5678")
	a.click(stashAction+5, sellerButtons+5)
	restart := application{configDir: a.configDir}
	if a.ui.visible || a.ui.sellerEditor != nil || !restart.loadSellers() || restart.sellers.Self != "Me#0001" ||
		!slices.Equal(restart.sellers.Friends, []string{"Иван#1234", "Anna#5678"}) {
		t.Fatal("save or reload", restart.sellers)
	}
	edit("", "")
	a.sellerKey(a.ui.sellerEditor.self, vkEscape)
	if !restart.loadSellers() || restart.sellers.Self != "Me#0001" {
		t.Fatal("cancel changed settings")
	}
	edit("", "")
	a.saveSellers()
	if !restart.loadSellers() || restart.sellers.Self != "" || len(restart.sellers.Friends) != 0 {
		t.Fatal("clear failed")
	}
	if err := os.WriteFile(a.sellerPath(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if restart.loadSellers() {
		t.Fatal("broken settings accepted")
	}
}
