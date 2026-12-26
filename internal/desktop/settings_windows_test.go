package desktop

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/version"
	"golang.org/x/sys/windows"
)

func TestSettingsTray(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := application{}
	menu, _, err := createMenu.Call()
	if menu == 0 {
		t.Fatal(err)
	}
	defer destroyMenu.Call(menu)
	a.fillTray(menu)
	labels := []string{"GoOrb v" + version.Number, "Settings", "Check Update", "Telegram", "Exit"}
	if n, _, _ := user.NewProc("GetMenuItemCount").Call(menu); int(n) != len(labels) {
		t.Fatal(n)
	}
	for i, label := range labels {
		var buf [80]uint16
		user.NewProc("GetMenuStringW").Call(menu, uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0x400)
		id, _, _ := user.NewProc("GetMenuItemID").Call(menu, uintptr(i))
		if windows.UTF16ToString(buf[:]) != label || id != uintptr(i) {
			t.Fatal(i, id, windows.UTF16ToString(buf[:]))
		}
	}
}

func TestSettingsLayout(t *testing.T) {
	work := rect{Left: -1920, Top: 40, Right: 0, Bottom: 1080}
	b := centeredBox(work, work, 600, 540)
	if b.Left != -1260 || b.Top != 290 {
		t.Fatal(b)
	}
	var s settingsWindow
	for _, dpi := range []int{96, 120, 144, 192} {
		s.canvas.dpi = dpi
		for id := firstSetting; id <= settingClient; id++ {
			if s.hit(point{int32(s.canvas.px(100)), int32(s.canvas.px(settingY(id) + 18))}) != id || settingY(id)+38 > settingsHeight {
				t.Fatal(id, dpi)
			}
		}
	}
}

func TestPrivateLeagueEditor(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(h)
	a := application{hwnd: h, configDir: t.TempDir(), leagues: config.Leagues{Current: []string{"Season"}}}
	a.settings.hwnd = h
	a.settings.canvas.init(96)
	defer a.settings.canvas.release()
	open := func(text string) *leagueEditor {
		a.activateSetting(settingLeague)
		d := a.settings.list
		if d == nil || d.choices[0].id != privateLeagueMenu {
			t.Fatal("missing private league entry", d)
		}
		d.index = 0
		a.chooseSetting()
		e := a.settings.leagueEditor
		if e == nil || e.field == 0 {
			t.Fatal("editor unavailable")
		}
		sendMessage.Call(e.field, wmSetText, 0, uintptr(unsafe.Pointer(wide(text))))
		return e
	}
	const private = "My League (PL12345)"
	e := open("bad/name")
	a.saveLeagueEditor()
	if e.err == "" || a.settings.leagueEditor != e {
		t.Fatal("invalid name accepted")
	}
	a.leagueKey(e.field, vkEscape)
	if a.settings.editing() || a.leagues.Name() != "Season" {
		t.Fatal("cancel changed the league")
	}
	open(private + "\r\nOther (PL2)\r\n")
	a.clickLeagueEditor(settingsAction+5, leagueButtons+5)
	saved := config.LoadLeagues(a.leaguePath(), nil)
	if a.settings.editing() || saved.Name() != private || len(saved.Custom) != 2 {
		t.Fatal("private league not saved", saved)
	}
	open(private)
	a.saveLeagueEditor()
	if a.leagues.Name() != private || len(a.leagues.Custom) != 1 {
		t.Fatal("removing another league changed the selection", a.leagues)
	}
	const id = "0123456789abcdef0123456789abcdef"
	a.offerClient = market.New()
	paste := func(text string) *leagueEditor {
		e := open(private)
		sendMessage.Call(e.session, wmSetText, 0, uintptr(unsafe.Pointer(wide(text))))
		a.saveLeagueEditor()
		return e
	}
	if e := paste("not a cookie"); e.err == "" || a.hasSession {
		t.Fatal("invalid session accepted")
	}
	a.settings.closeEditor()
	paste("POESESSID=" + id)
	raw, err := os.ReadFile(a.sessionPath())
	if err != nil || !a.hasSession || a.settings.editing() || strings.Contains(string(raw), id) {
		t.Fatal("session not saved or not encrypted", err)
	}
	restart := application{configDir: a.configDir, offerClient: market.New()}
	restart.loadSession()
	if !restart.hasSession {
		t.Fatal("session not restored")
	}
	if e := open(private); editorText(e.session) != "" {
		t.Fatal("saved session shown")
	}
	a.saveLeagueEditor()
	if !a.hasSession {
		t.Fatal("empty field removed the session")
	}
	open(private)
	a.clickLeagueEditor(margin+5, leagueButtons+5)
	if _, err := os.Stat(a.sessionPath()); a.hasSession || !errors.Is(err, os.ErrNotExist) {
		t.Fatal("session not forgotten", err)
	}
	a.settings.closeEditor()
	if err := os.WriteFile(a.sessionPath(), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if restart.loadSession(); restart.hasSession {
		t.Fatal("damaged session accepted")
	}
	open("")
	a.saveLeagueEditor()
	if a.leagues.Name() != "Season" || len(a.leagues.Custom) != 0 {
		t.Fatal("removed league still selected", a.leagues)
	}
}

func TestInlineChoices(t *testing.T) {
	a := application{configDir: t.TempDir()}
	a.settings.canvas.dpi = 96
	for _, id := range []int{settingLeague, settingMode, settingExtra, settingChat} {
		a.activateSetting(id)
		d := a.settings.list
		if d == nil || d.top < 0 || d.top+d.rows()*choiceHeight > settingsHeight {
			t.Fatal(id, d)
		}
		a.listKey(vkEscape)
		if a.settings.list != nil {
			t.Fatal("list not dismissed")
		}
	}
	a.activateSetting(settingExtra)
	d := a.settings.list
	d.scroll(120)
	if d.offset == 0 {
		t.Fatal("wheel did not scroll")
	}
	a.listKey(35)
	a.listKey(13)
	if a.leagues.RateLimitExtraMS != 10000 || a.settings.list != nil {
		t.Fatal("last option not applied")
	}
	a.activateSetting(settingChat)
	a.listKey(13)
	if a.settings.list.command != 0 {
		t.Fatal("command keys not shown")
	}
	a.listKey(vkEscape)
	if a.settings.list.command != -1 {
		t.Fatal("missing parent command list")
	}
	a.settingsPointer(point{10, 10}, true)
	if a.settings.list != nil {
		t.Fatal("outside click left list open")
	}
}

func TestChatCommandPage(t *testing.T) {
	a := application{configDir: t.TempDir(), commands: commandKeys{5, 6, 7, 8, 3}}
	a.settings.canvas.dpi = 96
	a.activateSetting(settingChat)
	a.settingsPointer(point{36, 100}, true)
	d := a.settings.list
	if d == nil || d.command != 0 || d.rows() != commandChoices || d.top+d.rows()*d.rowHeight() > settingsHeight {
		t.Fatal("expected all function keys and Off on one page", d)
	}
	a.settingsKey(vkF1+5, false)
	if a.commands[0] != 5 || a.settings.list != d {
		t.Fatal("overwrote a reserved key")
	}
	a.settingsKey(vkF1+11, false)
	if a.settings.list.command != -1 || loadCommandKeys(a.commandPath())[0] != 12 {
		t.Fatal("F12 did not save and return to commands")
	}
	a.settingsPointer(point{36, 100}, true)
	a.settingsPointer(point{36, 100}, true)
	if a.settings.list.command != -1 || loadCommandKeys(a.commandPath())[0] != 0 {
		t.Fatal("Off did not clear the command")
	}
}

func TestLeagueRefreshDuringSelection(t *testing.T) {
	a := application{configDir: t.TempDir(), refreshing: true}
	a.leagues.Current = []string{"Season A", "HC Season A"}
	a.leagues.Selected = "Standard"
	a.activateSetting(settingLeague)
	old := a.settings.list
	old.index = 2
	a.marketResult(marketResult{leagues: []string{"Season B", "HC Season B"}})
	if a.settings.list != nil || a.leagues.Name() != "Standard" {
		t.Fatal("league rows replaced during selection")
	}
	// A stale selection must also fail the final validation.
	a.settings.list = old
	a.chooseSetting()
	if a.leagues.Name() != "Standard" {
		t.Fatal("stale selection changed league")
	}
	a.activateSetting(settingLeague)
	a.settings.list.index = 2
	a.chooseSetting()
	if a.leagues.Name() != "HC Season B" {
		t.Fatal("new league unavailable")
	}
	a.refreshing = true
	a.activateSetting(settingLeague)
	a.marketResult(marketResult{err: errors.New("offline")})
	d := a.settings.list
	if d == nil || d.choices[len(d.choices)-1].label != "Offline · saved leagues" {
		t.Fatal("stale league status")
	}
}

func TestSettingsKeyRepeat(t *testing.T) {
	for _, key := range []uintptr{vkEnter, vkSpace} {
		a := application{}
		a.settings.focus = settingChat
		a.settingsKey(key, false)
		a.settingsKey(key, true)
		if d := a.settings.list; d == nil || d.command != -1 {
			t.Fatal("held key entered submenu", key)
		}
		a.settingsKey(key, false)
		if a.settings.list.command != 0 {
			t.Fatal("second press ignored")
		}
		a.settingsKey(vkEscape, false)
		a.settingsKey(vkEscape, true)
		if a.settings.list == nil {
			t.Fatal("held escape closed both menus")
		}
	}
}

func TestSettingsLanguageAndDPI(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	app = application{configDir: t.TempDir()}
	defer func() { app = application{} }()
	s := &app.settings
	if err := s.create(&app); err != nil {
		t.Fatal(err)
	}
	defer destroyWindow.Call(s.hwnd)
	app.activateSetting(settingExtra)
	app.listKey(vkEnd)
	before := s.list.index
	app.rememberLanguage(item.Russian)
	if editorText(s.hwnd) != "GoOrb  ·  Настройки" || s.list.choices[0].label != "0,5 с" || s.list.index != before {
		t.Fatal("settings not translated in place", editorText(s.hwnd), s.list)
	}
	app.listKey(vkEscape)
	app.activateSetting(settingSellers)
	field := s.sellerEditor.friends
	sendMessage.Call(field, wmSetText, 0, uintptr(unsafe.Pointer(wide("Example#1234"))))
	sendMessage.Call(field, 0xb1, 2, 6)
	for _, dpi := range []int{96, 144, 120, 96} {
		b := rect{Right: 960, Bottom: 960}
		sendMessage.Call(s.hwnd, wmDPIChanged, uintptr(dpi)*65537, uintptr(unsafe.Pointer(&b)))
		var child rect
		getWindowRect.Call(field, uintptr(unsafe.Pointer(&child)))
		sel, _, _ := sendMessage.Call(field, 0xb0, 0, 0)
		if s.canvas.dpi > dpi || s.canvas.dpi <= 0 || int(child.Right-child.Left) != s.canvas.px(settingsWidth-2*margin-18) || editorText(field) != "Example#1234" || sel != 6<<16|2 {
			t.Fatal("editor state changed", dpi, s.canvas.dpi, child, sel)
		}
	}
	big := rect{Right: 2560, Bottom: 1440}
	s.layout(big, big, 144)
	if s.canvas.dpi != 144 || s.canvas.bufferWidth != settingsWidth*3/2 {
		t.Fatal("150% scale not applied")
	}
	s.closeEditor()
	app.openBinding(-1)
	sendMessage.Call(s.binding.field, wmSetText, 0, uintptr(unsafe.Pointer(wide("/whois Example"))))
	s.layout(big, big, 96)
	if editorText(s.binding.field) != "/whois Example" {
		t.Fatal("command draft lost")
	}
}

func TestNativeSettings(t *testing.T) {
	if os.Getenv("GOORB_UI_TEST") != "1" {
		t.Skip("requires interactive desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	app = application{configDir: t.TempDir()}
	defer func() {
		if app.settings.hwnd != 0 {
			destroyWindow.Call(app.settings.hwnd)
		}
		app = application{}
	}()
	wndProc(0, wmTray, 1, 0x202)
	h := app.settings.hwnd
	if h == 0 {
		t.Fatal("left click did not open settings")
	}
	updateWindow.Call(h)
	if app.settings.canvas.dc == 0 {
		t.Fatal("window not painted")
	}
	app.selectTray(settingsMenu)
	if h != app.settings.hwnd {
		t.Fatal("duplicate window")
	}
	sendMessage.Call(h, 0x100, vkEscape, 0)
	sendMessage.Call(h, 0x08, 0, 0)
	app.updateFocus(0, true)
	if app.settings.hwnd != h {
		t.Fatal("settings closed on Escape or focus change")
	}
	app.activateSetting(settingCache)
	updateWindow.Call(h)
	if d := app.settings.list; d == nil || d.id != settingCache || len(d.choices) != 4 {
		t.Fatal("cache settings unavailable")
	}
	app.settingsKey(vkEscape, false)
	for _, disabled := range []bool{true, false} {
		click := uintptr(app.settings.canvas.px(settingsWidth-39)) | uintptr(app.settings.canvas.px(settingY(settingGuard)+18))<<16
		sendMessage.Call(h, wmLeftUp, 0, click)
		updateWindow.Call(h)
		if app.leagues.DisableRateLimitGuard != disabled || app.settings.hwnd != h {
			t.Fatal("guard checkbox", disabled)
		}
	}
	app.activateSetting(settingLimits)
	if !app.leagues.ShowRateLimit || app.settings.hwnd != h {
		t.Fatal("limit toggle")
	}
	sendMessage.Call(h, 0x10, 0, 0)
	if app.settings.hwnd != 0 || app.settings.canvas.dc != 0 {
		t.Fatal("window not released")
	}
	app.selectTray(settingsMenu)
	if app.settings.hwnd == 0 {
		t.Fatal("cannot reopen settings")
	}
	h = app.settings.hwnd
	app.activateSetting(settingSellers)
	updateWindow.Call(h)
	e := app.settings.sellerEditor
	if e == nil || app.ui.visible {
		t.Fatal("seller editor must be inside settings")
	}
	for _, field := range []uintptr{e.self, e.friends, e.enemies} {
		parent, _, _ := user.NewProc("GetParent").Call(field)
		if parent != h {
			t.Fatal("wrong parent", parent)
		}
	}
	sendMessage.Call(e.friends, 0xc, 0, uintptr(unsafe.Pointer(wide("Friend#1234"))))
	app.updateFocus(0, true)
	if app.settings.sellerEditor != e || editorText(e.friends) != "Friend#1234" {
		t.Fatal("lost seller fields on blur")
	}
	app.sellerKey(e.self, vkEscape)
	if app.settings.hwnd != h || app.settings.sellerEditor != nil {
		t.Fatal("cancel should return to settings")
	}
	checkCommandEditor(t)
}
