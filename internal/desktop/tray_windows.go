package desktop

import (
	"strings"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/version"
	"golang.org/x/sys/windows"
)

func (a *application) tooltip(label string) {
	copy(a.tray.tip[:], windows.StringToUTF16("GoOrb "+version.Number+"  •  "+label))
}

func (a *application) priceTooltip() {
	key := a.shortcuts().priceHint()
	if key == "" {
		key = a.language().Text("Not assigned", "Не назначено")
	}
	a.tooltip(a.language().Text("Price Check • ", "Проверка цены • ") + key)
}

// Windows sends the same NIN_BALLOONUSERCLICK for every notification on an icon.
func (a *application) notify(title, body string, icon uint32, onClick func()) {
	n := a.tray
	n.flags, n.infoFlags = 0x10, icon // NIF_INFO
	copy(n.title[:], windows.StringToUTF16(title))
	copy(n.info[:], windows.StringToUTF16(body))
	if ok, _, _ := trayIcon.Call(1, uintptr(unsafe.Pointer(&n))); ok != 0 {
		a.balloonClick = onClick
	}
}

func addMenuItem(menu, flags, id uintptr, label string) {
	label = strings.ReplaceAll(label, "&", "&&")
	appendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(wide(label))))
}

const (
	settingsMenu = iota + 1
	updateMenu
	telegramMenu
	exitMenu
)

func (a *application) fillTray(menu uintptr) {
	tr := a.language().Text
	addMenuItem(menu, 1, 0, "GoOrb v"+version.Number)
	addMenuItem(menu, 0, settingsMenu, tr("Settings", "Настройки"))
	var disabled uintptr
	if a.demo || a.updates.busy != "" {
		disabled = 1
	}
	addMenuItem(menu, disabled, updateMenu, tr("Check Update", "Проверить обновления"))
	addMenuItem(menu, 0, telegramMenu, "Telegram")
	addMenuItem(menu, 0, exitMenu, tr("Exit", "Выход"))
}

func (a *application) menu() {
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	defer destroyMenu.Call(menu)
	a.fillTray(menu)
	p := cursor()
	setForeground.Call(a.hwnd)
	id, _, _ := trackMenu.Call(menu, 0x102, uintptr(p.x), uintptr(p.y), 0, a.hwnd, 0)
	postMessage.Call(a.hwnd, 0, 0, 0)
	a.selectTray(id)
}

func (a *application) selectTray(id uintptr) {
	tr := a.language().Text
	switch id {
	case settingsMenu:
		a.openSettings()
	case telegramMenu:
		const channel = "https://t.me/GoOrbushka"
		if err := windows.ShellExecute(0, wide("open"), wide(channel), nil, nil, 1); err != nil {
			showMessage("GoOrb", tr("Could not open ", "Не удалось открыть ")+channel, 0x30)
		}
	case updateMenu:
		if a.updates.available.Version != "" {
			a.offerUpdate()
		} else {
			a.checkUpdate(true)
		}
	case exitMenu:
		postQuit.Call(0)
	}
}
