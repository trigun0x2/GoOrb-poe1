package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/localfile"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"github.com/ward-sentry/GoOrb/internal/version"
	"golang.org/x/sys/windows"
)

type leaguePrefs struct {
	Current          []string          `json:"current"`
	Updated          time.Time         `json:"updated"`
	Selected         string            `json:"selected,omitempty"`
	Mode             trade.ListingMode `json:"listingMode,omitempty"`
	ShowRateLimit    bool              `json:"showRateLimit,omitempty"`
	RateLimitExtraMS int64             `json:"rateLimitExtraMs,omitempty"`
}

func (p leaguePrefs) limitExtra() time.Duration {
	ms := p.RateLimitExtraMS
	if ms < market.MinLimitExtra.Milliseconds() || ms > market.MaxLimitExtra.Milliseconds() || ms%extraStep.Milliseconds() != 0 {
		return market.DefaultLimitExtra
	}
	return time.Duration(ms) * time.Millisecond
}

func (a *application) applyLimitExtra() {
	extra := a.leagues.limitExtra()
	if a.offerClient != nil {
		a.offerClient.SetLimitExtra(extra)
	}
	if a.exchange.client != nil {
		a.exchange.client.SetLimitExtra(extra)
	}
}

func loadLeagues(path string, extra []string) leaguePrefs {
	fallback := leaguePrefs{Current: []string{"Conquerors of Wraeclast", "HC Conquerors of Wraeclast"}, Mode: trade.Online}
	data, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	var p leaguePrefs
	if json.Unmarshal(data, &p) != nil || len(p.Current) == 0 || len(p.Current) > 16 {
		return fallback
	}
	for _, name := range p.Current {
		if trade.ValidateLeague(name) != nil {
			return fallback
		}
	}
	p.checkSelection(extra)
	return p
}

func (p leaguePrefs) public(name string) bool {
	return name == "Standard" || name == "Hardcore" || slices.Contains(p.Current, name)
}

func (p *leaguePrefs) checkSelection(extra []string) {
	p.Mode = p.Mode.Normalize()
	if !p.public(p.Selected) && !slices.Contains(extra, p.Selected) {
		p.Selected = ""
	}
}

func (p leaguePrefs) save(path string) error {
	return saveJSON(path, p)
}

func saveJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return localfile.Replace(path, data)
}

func (a *application) leagueOptions() []string {
	names := slices.Clone(a.leagues.Current)
	for _, list := range [][]string{{"Standard", "Hardcore"}, a.cfg.Leagues} {
		for _, name := range list {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

func (a *application) leagueName() string {
	if a.leagues.Selected != "" {
		return a.leagues.Selected
	}
	if len(a.leagues.Current) > 0 {
		return a.leagues.Current[0]
	}
	return "Standard"
}

func (a *application) applyLeagues(p leaguePrefs) {
	previous := a.leagueName()
	previousMode := a.leagues.Mode
	previousLimits := a.leagues.ShowRateLimit
	previousExtra := a.leagues.limitExtra()
	p.checkSelection(a.cfg.Leagues)
	a.leagues = p
	if previousExtra != p.limitExtra() {
		a.applyLimitExtra()
		a.redraw()
	}
	if previous != a.leagueName() {
		a.ui.finishEdit(false)
		a.generation++
		a.snapshot = nil
		a.resetQuery()
		a.ui.status = idleStatus
		a.redraw()
	}
	if err := a.leagues.save(a.leaguePath); err != nil {
		slog.Warn("league settings not saved", "error", err)
		if previous != a.leagueName() {
			windows.MessageBox(0, wide(a.language().Text("League selected for this session. Could not save leagues.json.", "Лига выбрана до выхода из программы. Не удалось сохранить leagues.json.")), wide("GoOrb"), 0x30)
		} else if previousMode != p.Mode {
			windows.MessageBox(0, wide(a.language().Text("Could not save the default search mode. It will apply until you exit GoOrb.", "Не удалось сохранить режим поиска. Он будет действовать до выхода из GoOrb.")), wide("GoOrb"), 0x30)
		} else if previousLimits != p.ShowRateLimit {
			windows.MessageBox(0, wide(a.language().Text("Rate limit display changed for this session only.", "Отображение лимитов изменено только до выхода из GoOrb.")), wide("GoOrb"), 0x30)
		} else if previousExtra != p.limitExtra() {
			windows.MessageBox(0, wide(a.language().Text("Extra time changed for this session only.", "Запас времени изменён только до выхода из GoOrb.")), wide("GoOrb"), 0x30)
		}
	}
}

func addMenuItem(menu, flags, id uintptr, label string) bool {
	label = strings.ReplaceAll(label, "&", "&&")
	ok, _, _ := appendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(wide(label))))
	return ok != 0
}

var listingModes = [...]trade.ListingMode{trade.Online, trade.Instant, trade.Available}

const (
	rateLimitMenu     = endCommands
	loginMenu         = rateLimitMenu + 1
	cancelLoginMenu   = loginMenu + 1
	forgetProfileMenu = cancelLoginMenu + 1
	firstExtra        = forgetProfileMenu + 1
	extraStep         = 500 * time.Millisecond
	firstMode         = firstExtra + uintptr((market.MaxLimitExtra-market.MinLimitExtra)/extraStep+1)
	firstLeague       = firstMode + uintptr(len(listingModes))
)

func extraForMenu(id uintptr) time.Duration {
	return market.MinLimitExtra + time.Duration(id-firstExtra)*extraStep
}

func (a *application) limitExtraLabel(d time.Duration) string {
	tr := a.language().Text
	number := strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
	return strings.ReplaceAll(number, ".", tr(".", ",")) + tr(" s", " с")
}

func (a *application) addLimitExtraMenu(parent uintptr) {
	tr := a.language().Text
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	selected := a.leagues.limitExtra()
	title := tr("Extra time to prevent spurious rate limiting", "Запас времени для лимитов запросов")
	if !addMenuItem(parent, 0x10, menu, title+"\t"+a.limitExtraLabel(selected)) {
		destroyMenu.Call(menu)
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
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	if !addMenuItem(parent, 0x10, menu, tr("Default search mode", "Режим поиска по умолчанию")) {
		destroyMenu.Call(menu)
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

// Take a snapshot before TrackPopupMenu starts its nested Windows message loop.
func (a *application) menu() {
	tr := a.language().Text
	a.refreshLeagues()
	names := a.leagueOptions()
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	defer destroyMenu.Call(menu)
	add := func(flags, id uintptr, label string) {
		addMenuItem(menu, flags, id, label)
	}
	add(1, 0, "GoOrb "+version.Number+"    "+a.cfg.Hotkey)
	add(1, 0, tr("Game client · EN", "Клиент игры · RU"))
	if !a.demo {
		if a.lastClient.state == clientElevated {
			add(0, 9, a.lastClient.label(a.language())+"…")
		} else {
			add(1, 0, a.lastClient.label(a.language()))
		}
		a.addLoginMenu(menu)
		a.addModeMenu(menu)
		var checked uintptr
		if a.leagues.ShowRateLimit {
			checked = 8
		}
		add(checked, rateLimitMenu, tr("Show rate limit", "Показывать лимиты запросов"))
		a.addLimitExtraMenu(menu)
		a.addCommandMenu(menu)
	}
	add(0x800, 0, "")
	add(1, 0, tr("Trade league", "Лига торговли"))
	for i, name := range names {
		var flags uintptr
		if name == a.leagueName() {
			flags = 8
		}
		add(flags, firstLeague+uintptr(i), name)
	}
	if a.refreshing {
		add(1, 0, tr("Updating leagues…", "Обновление лиг…"))
	} else if a.leagueOffline {
		add(1, 0, tr("Offline · saved leagues", "Нет соединения · сохранённые лиги"))
	}
	add(0x800, 0, "")
	if !a.demo {
		if a.importing {
			add(1, 0, tr("Reading trade JSON…", "Чтение лотов из JSON…"))
		} else {
			add(0, 4, tr("Paste trade JSON", "Вставить JSON с лотами"))
			if a.snapshot != nil {
				add(0, 5, tr("Clear imported listings", "Очистить импортированные лоты"))
			}
		}
	}
	if !a.demo {
		add(0x800, 0, "")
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
	add(0, 2, tr("About / License", "О программе и лицензия"))
	add(0, 6, tr("Montserrat font license", "Лицензия шрифта Montserrat"))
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
			windows.MessageBox(0, wide(tr("Could not open ", "Не удалось открыть ")+channel), wide("GoOrb"), 0x30)
		}
	case 7:
		if a.updates.available.Version != "" {
			a.offerUpdate()
		} else {
			a.checkUpdate(true)
		}
	case 2:
		a.about()
	case 6:
		windows.MessageBox(0, wide(fontLicense), wide("Montserrat · SIL Open Font License 1.1"), 0)
	case 3:
		postQuit.Call(0)
	case 4:
		a.importListings()
	case 5:
		a.snapshot = nil
		a.clearOffers()
		a.redraw()
	}
}
