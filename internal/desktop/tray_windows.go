package desktop

import (
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"github.com/ward-sentry/GoOrb/internal/version"
	"golang.org/x/sys/windows"
)

func (a *application) tooltip(label string) {
	copy(a.tray.tip[:], windows.StringToUTF16("GoOrb "+version.Number+"  •  "+label))
}

func (a *application) priceTooltip() {
	a.tooltip(a.language().Text("Price Check • ", "Проверка цены • ") + a.shortcuts().Price.String())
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

func addMenuItem(menu, flags, id uintptr, label string) bool {
	label = strings.ReplaceAll(label, "&", "&&")
	ok, _, _ := appendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(wide(label))))
	return ok != 0
}

// DestroyMenu on the parent also releases each attached submenu.
func addSubmenu(parent uintptr, label string) uintptr {
	menu, _, _ := createMenu.Call()
	if menu != 0 && !addMenuItem(parent, 0x10, menu, label) {
		destroyMenu.Call(menu)
		return 0
	}
	return menu
}

var listingModes = [...]trade.ListingMode{trade.Online, trade.Instant, trade.Available}

const (
	rateLimitMenu     = endCommands
	loginMenu         = rateLimitMenu + 1
	cancelLoginMenu   = loginMenu + 1
	forgetProfileMenu = cancelLoginMenu + 1
	priceBindMenu     = forgetProfileMenu + 1
	regexBindMenu     = priceBindMenu + 1
	firstExtra        = regexBindMenu + 1
	firstMode         = firstExtra + uintptr((market.MaxLimitExtra-market.MinLimitExtra)/config.LimitStep+1)
	firstLeague       = firstMode + uintptr(len(listingModes))
)

func extraForMenu(id uintptr) time.Duration {
	return market.MinLimitExtra + time.Duration(id-firstExtra)*config.LimitStep
}

func (a *application) limitExtraLabel(d time.Duration) string {
	tr := a.language().Text
	number := strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
	return strings.ReplaceAll(number, ".", tr(".", ",")) + tr(" s", " с")
}

func (a *application) addLimitExtraMenu(parent uintptr) {
	tr := a.language().Text
	selected := a.leagues.LimitExtra()
	title := tr("Extra time to prevent spurious rate limiting", "Запас времени для лимитов запросов")
	menu := addSubmenu(parent, title+"\t"+a.limitExtraLabel(selected))
	if menu == 0 {
		return
	}
	for id := firstExtra; id < firstMode; id++ {
		d := extraForMenu(id)
		name := a.limitExtraLabel(d)
		if d == market.DefaultLimitExtra {
			name += tr("  (default)", "  (по умолчанию)")
		}
		var flags uintptr
		if d == selected {
			flags = 8
		}
		addMenuItem(menu, flags, id, name)
	}
}

func (a *application) addModeMenu(parent uintptr) {
	tr := a.language().Text
	menu := addSubmenu(parent, tr("Default search mode", "Режим поиска по умолчанию"))
	if menu == 0 {
		return
	}
	for i, mode := range listingModes {
		var flags uintptr
		if mode == a.leagues.Mode {
			flags = 8
		}
		label := tr("Online", "Онлайн")
		switch mode {
		case trade.Instant:
			label = tr("Instant buyout", "Инста")
		case trade.Available:
			label = tr("Online + instant buyout", "Онлайн + инста")
		}
		addMenuItem(menu, flags, firstMode+uintptr(i), label)
	}
}

func (a *application) addLeagueMenu(parent uintptr, names []string) {
	tr := a.language().Text
	selected := a.leagues.Name()
	menu := addSubmenu(parent, tr("Trade league", "Лига торговли")+" · "+selected)
	if menu == 0 {
		return
	}
	for i, name := range names {
		var flags uintptr
		if name == selected {
			flags = 8
		}
		addMenuItem(menu, flags, firstLeague+uintptr(i), name)
	}
	if a.refreshing {
		addMenuItem(menu, 1, 0, tr("Updating leagues…", "Обновление лиг…"))
	} else if a.leagueOffline {
		addMenuItem(menu, 1, 0, tr("Offline · saved leagues", "Нет соединения · сохранённые лиги"))
	}
}

// Take a snapshot before TrackPopupMenu starts its nested Windows message loop.
func (a *application) menu() {
	tr := a.language().Text
	a.refreshLeagues()
	names := a.leagues.Options(a.cfg.Leagues)
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	defer destroyMenu.Call(menu)
	add := func(flags, id uintptr, label string) {
		addMenuItem(menu, flags, id, label)
	}
	keys := a.shortcuts()
	add(1, 0, "GoOrb "+version.Number+"    "+keys.Price.String())
	add(1, 0, tr("Game client · EN", "Клиент игры · RU"))
	if !a.demo {
		if a.lastClient.state == clientElevated {
			add(0, 9, a.lastClient.label(a.language())+"…")
		} else {
			add(1, 0, a.lastClient.label(a.language()))
		}
		if showOAuthMenu {
			a.addLoginMenu(menu)
		}
		a.addModeMenu(menu)
		add(0, 5, tr("Me, friends & enemies…", "Я, друзья и враги…"))
		var checked uintptr
		if a.leagues.ShowRateLimit {
			checked = 8
		}
		add(checked, rateLimitMenu, tr("Show rate limit", "Показывать лимиты запросов"))
		a.addLimitExtraMenu(menu)
		if a.offerClient != nil {
			if a.diagnostics != nil {
				add(1, 0, tr("Ping Trade · open", "Ping Trade · открыто"))
			} else {
				add(0, 4, "Ping Trade…")
			}
		}
		if sub := addSubmenu(menu, "Bind"); sub != 0 {
			addMenuItem(sub, 0, priceBindMenu, tr("Price check", "Проверка цены")+" ("+keys.Price.String()+")")
			addMenuItem(sub, 0, regexBindMenu, "Regex ("+keys.Regex.String()+")")
		}
		a.addCommandMenu(menu)
	}
	a.addLeagueMenu(menu, names)
	add(0x800, 0, "")
	if !a.demo {
		switch {
		case a.updates.busy != "":
			add(1, 0, a.updates.busy)
		case a.updates.available.Version != "":
			add(0, 7, tr("Update to ", "Обновить до ")+a.updates.available.Version+"…")
		default:
			add(0, 7, tr("Check for updates", "Проверить обновления"))
		}
	}
	add(0, 8, tr("Telegram channel", "Канал в Telegram")+" · @GoOrbushka")
	add(0, 3, tr("Exit", "Выход"))
	p := cursor()
	setForeground.Call(a.hwnd)
	id, _, _ := trackMenu.Call(menu, 0x102, uintptr(p.x), uintptr(p.y), 0, a.hwnd, 0)
	postMessage.Call(a.hwnd, 0, 0, 0)
	if !a.demo && id >= customCommandMenu && id <= customCommandMenu+uintptr(len(a.custom)) {
		a.openBinding(int(id) - customCommandMenu - 1)
		return
	}
	if !a.demo && id >= firstCommand && id < endCommands {
		a.selectCommand(id)
		return
	}
	if !a.demo && id >= firstExtra && id < firstMode {
		prefs := a.leagues
		prefs.RateLimitExtraMS = extraForMenu(id).Milliseconds()
		a.applyLeagues(prefs)
		return
	}
	if !a.demo && id >= firstMode && id < firstLeague {
		prefs := a.leagues
		prefs.Mode = listingModes[id-firstMode]
		a.applyLeagues(prefs)
		return
	}
	if id >= firstLeague && id < firstLeague+uintptr(len(names)) {
		prefs := a.leagues
		prefs.Selected = names[id-firstLeague]
		a.applyLeagues(prefs)
		return
	}
	switch id {
	case priceBindMenu:
		a.openBinding(bindPrice)
	case regexBindMenu:
		a.openBinding(bindRegex)
	case loginMenu:
		a.startLogin()
	case cancelLoginMenu:
		if a.login.cancel != nil {
			a.login.cancel()
			a.login = loginState{}
		}
	case forgetProfileMenu:
		a.login.profile = ""
	case rateLimitMenu:
		a.setLimitMode(!a.leagues.ShowRateLimit)
	case 9:
		a.showAdminHelp()
	case 8:
		const channel = "https://t.me/GoOrbushka"
		if err := windows.ShellExecute(0, wide("open"), wide(channel), nil, nil, 1); err != nil {
			showMessage("GoOrb", tr("Could not open ", "Не удалось открыть ")+channel, 0x30)
		}
	case 7:
		if a.updates.available.Version != "" {
			a.offerUpdate()
		} else {
			a.checkUpdate(true)
		}
	case 3:
		postQuit.Call(0)
	case 4:
		a.openDiagnostics()
	case 5:
		a.openSellers()
	}
}
