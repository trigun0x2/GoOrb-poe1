package desktop

import (
	"runtime"
	"testing"
)

func TestLoginMenu(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var a application
	check := func(want uintptr, position uintptr) {
		t.Helper()
		menu, _, err := createMenu.Call()
		if menu == 0 {
			t.Fatal(err)
		}
		defer destroyMenu.Call(menu)
		a.addLoginMenu(menu)
		count, _, _ := user.NewProc("GetMenuItemCount").Call(menu)
		id, _, _ := user.NewProc("GetMenuItemID").Call(menu, position)
		if count != position+1 || id != want {
			t.Fatal("login menu", count, id, want)
		}
	}
	check(loginMenu, 0)
	a.cfg.OAuthClientID = "goorb-test"
	a.cfg.OAuthRedirectURI = "http://127.0.0.1:49173/callback"
	check(loginMenu, 0)
	a.login.cancel = func() {}
	check(cancelLoginMenu, 0)
	a.login = loginState{profile: "Тест#1234"}
	check(forgetProfileMenu, 1)
}
