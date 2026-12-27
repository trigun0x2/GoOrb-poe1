package desktop

import (
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/localfile"
	"github.com/ward-sentry/GoOrb/internal/market"
)

func (a *application) leaguePath() string {
	return filepath.Join(a.configDir, "leagues.json")
}

func (a *application) applyLimitSettings() {
	extra := a.leagues.LimitExtra()
	guard := !a.leagues.DisableRateLimitGuard
	if a.offerClient != nil {
		a.offerClient.SetLimitExtra(extra)
		a.offerClient.SetRateLimitGuard(guard)
	}
	if a.exchange.client != nil {
		a.exchange.client.SetLimitExtra(extra)
		a.exchange.client.SetRateLimitGuard(guard)
	}
}

// Discard results that belong to another league or session.
func (a *application) restartSearch() {
	a.ui.finishEdit(false)
	a.generation++
	a.resetQuery()
	a.ui.status = idleStatus
	a.redraw()
}

func (a *application) applyPrivateLeagues() {
	if a.offerClient != nil {
		a.offerClient.SetPrivateLeagues(slices.DeleteFunc(slices.Clone(a.leagues.Custom), a.leagues.IsPublic))
	}
}

func (a *application) applyLeagues(p config.Leagues) {
	previous := a.leagues.Name()
	previousMode := a.leagues.Mode
	previousLimits := a.leagues.ShowRateLimit
	previousExtra := a.leagues.LimitExtra()
	guardChanged := a.leagues.DisableRateLimitGuard != p.DisableRateLimitGuard
	oldCache := a.leagues.DisabledCaches
	customChanged := !slices.Equal(a.leagues.Custom, p.Custom)
	p.Normalize(a.cfg.Leagues)
	a.leagues = p
	a.applyPrivateLeagues()
	if next := p.DisabledCaches; next != oldCache {
		if next.Search {
			a.offerCache = nil
		} else if next.Fetch && !oldCache.Fetch {
			for link, o := range a.offerCache {
				a.offerCache[link] = o.SearchOnly()
			}
		}
		if next.Fetch != oldCache.Fetch && a.offerClient != nil {
			a.offerClient.DisableFetchCache(next.Fetch)
		}
		if next.Ninja {
			a.quotes = nil
		}
		if next.Ninja != oldCache.Ninja && a.marketClient != nil {
			go a.marketClient.DisableNinjaCache(next.Ninja) // A download can hold the lock.
		}
	}
	if guardChanged || previousExtra != p.LimitExtra() {
		a.applyLimitSettings()
		a.redraw()
	}
	if previous != a.leagues.Name() {
		a.restartSearch()
	}
	if a.configDir == "" {
		return
	}
	if err := localfile.WriteJSON(a.leaguePath(), a.leagues); err != nil {
		slog.Warn("league settings not saved", "error", err)
		if previous != a.leagues.Name() {
			showMessage("GoOrb", a.language().Text("League selected for this session. Could not save leagues.json.", "Лига выбрана до выхода из программы. Не удалось сохранить leagues.json."), 0x30)
		} else if customChanged {
			showMessage("GoOrb", a.language().Text("Private leagues changed for this session only.", "Список частных лиг изменён только до выхода из GoOrb."), 0x30)
		} else if oldCache != p.DisabledCaches {
			showMessage("GoOrb", a.language().Text("Cache settings changed for this session only.", "Настройки кеша изменены только до выхода из GoOrb."), 0x30)
		} else if previousMode != p.Mode {
			showMessage("GoOrb", a.language().Text("Could not save the default search mode. It will apply until you exit GoOrb.", "Не удалось сохранить режим поиска. Он будет действовать до выхода из GoOrb."), 0x30)
		} else if previousLimits != p.ShowRateLimit {
			showMessage("GoOrb", a.language().Text("Rate limit display changed for this session only.", "Отображение лимитов изменено только до выхода из GoOrb."), 0x30)
		} else if guardChanged {
			showMessage("GoOrb", a.language().Text("Rate Limit Guard changed for this session only.", "Настройка защиты от лимитов изменена только до выхода из GoOrb."), 0x30)
		} else if previousExtra != p.LimitExtra() {
			showMessage("GoOrb", a.language().Text("Extra time changed for this session only.", "Запас времени изменён только до выхода из GoOrb."), 0x30)
		}
	}
}

const (
	leagueFieldY      = 142
	leagueFieldHeight = 130
	sessionFieldY     = 318
	leagueButtons     = 484
)

type leagueEditor struct {
	field, session uintptr
	err            string
}

func (a *application) openLeagueEditor() {
	s := &a.settings
	e := &leagueEditor{}
	s.leagueEditor = e
	s.redraw()
	value := strings.Join(a.leagues.Custom, "\r\n")
	if value != "" {
		value += "\r\n" // ready for another name
	}
	e.field = s.canvas.editField(s.hwnd, settingsWidth, value, leagueFieldY+7, leagueFieldHeight-14, accountListLimit, 0x50201044)
	// ES_PASSWORD. Never put the saved session back on screen.
	e.session = s.canvas.editField(s.hwnd, settingsWidth, "", sessionFieldY+7, 23, 128, 0x500000a0)
	if e.field == 0 || e.session == 0 {
		s.closeEditor()
		showMessage("GoOrb", a.language().Text("Editor unavailable", "Не удалось открыть редактор"), 0x30)
		return
	}
	setFocus.Call(e.field)
	end := uintptr(utf16Len(value))
	sendMessage.Call(e.field, 0xb1, end, end)
}

// Save the list and switch to the first added league. An empty session field
// keeps the saved session.
func (a *application) saveLeagueEditor() {
	e := a.settings.leagueEditor
	tr := a.language().Text
	defer a.settings.redraw()
	names, err := config.CustomLeagues(strings.Split(editorText(e.field), "\n"))
	if err != nil {
		e.err = tr("Up to 16 names, 100 characters each, without / \\ ? #", "До 16 названий, каждое до 100 знаков, без / \\ ? #")
		return
	}
	if text := strings.TrimSpace(editorText(e.session)); text != "" {
		id, ok := market.ParseSession(text)
		if !ok {
			e.err = tr("POESESSID should be 32 characters: 0–9 and a–f", "POESESSID состоит из 32 знаков: 0–9 и a–f")
			return
		}
		if err := a.saveSession(id); err != nil {
			slog.Warn("trade session not saved", "error", err)
			e.err = tr("Could not save the session", "Не удалось сохранить сессию")
			return
		}
	}
	p := a.leagues
	for _, name := range names {
		if !slices.Contains(p.Custom, name) {
			p.Selected = name
			break
		}
	}
	p.Custom = names
	a.settings.closeEditor()
	a.applyLeagues(p)
	a.refreshLeagueList()
}

func (a *application) leagueKey(h, key uintptr) bool {
	e := a.settings.leagueEditor
	if h != e.field && h != e.session && h != a.settings.hwnd {
		return false
	}
	switch {
	case key == vkEscape:
		a.settings.closeEditor()
	case key == vkEnter && (h == e.session || pressed(0x11)):
		a.saveLeagueEditor()
	case key == vkTab && h == e.field:
		setFocus.Call(e.session)
	case key == vkTab:
		setFocus.Call(e.field)
	default:
		return false
	}
	return true
}

func (a *application) clickLeagueEditor(x, y int) {
	e := a.settings.leagueEditor
	switch {
	case x < margin || x >= settingsWidth-margin:
	case y >= leagueFieldY && y < leagueFieldY+leagueFieldHeight:
		setFocus.Call(e.field)
	case y >= sessionFieldY && y < sessionFieldY+36:
		setFocus.Call(e.session)
	case y < leagueButtons || y >= leagueButtons+34:
	case x >= settingsAction:
		a.saveLeagueEditor()
	case x >= settingsAction-110 && x < settingsAction-10:
		a.settings.closeEditor()
	case x < margin+150 && a.hasSession:
		e.err = ""
		if err := a.forgetSession(); err != nil {
			slog.Warn("trade session file not deleted", "error", err)
			e.err = a.language().Text("Session no longer used, but session.dat could not be deleted", "Сессия отключена, но удалить session.dat не удалось")
		}
		a.settings.redraw()
	}
}

func (a *application) drawLeagueEditor() {
	u := &a.settings.canvas
	tr := a.language().Text
	w := settingsWidth - 2*margin
	field := func(y, height int) {
		u.rounded(margin, y, w, height, lineColor)
		u.rounded(margin+1, y+1, w-2, height-2, panel)
	}
	u.text(margin, 43, w, 32, 1, gold, tr("Private leagues", "Частные лиги"), false)
	u.text(margin, 77, w, 24, 5, dim, tr("Copy the exact name from the trade site, e.g. My League (PL12345).", "Точное название с сайта торговли, например My League (PL12345)."), false)
	u.text(margin, 114, w, 24, 3, dim, tr("League names  ·  one per line", "Названия лиг  ·  по одному на строку"), false)
	field(leagueFieldY, leagueFieldHeight)
	label, tint := tr("POESESSID cookie  ·  optional", "Cookie POESESSID  ·  необязательно"), uintptr(dim)
	if a.hasSession {
		label, tint = tr("POESESSID saved  ·  paste a new one to replace it", "POESESSID сохранён  ·  вставь новый для замены"), mint
	}
	u.text(margin, sessionFieldY-28, w, 24, 3, tint, label, false)
	field(sessionFieldY, 36)
	for i, line := range []string{
		tr("The trade site may need it to show private leagues you have joined.", "Может понадобиться сайту, чтобы показать лоты твоей частной лиги."),
		tr("It gives access to your account, so never share it. GoOrb encrypts it on", "Он даёт доступ к аккаунту, никому его не передавай. GoOrb шифрует его на"),
		tr("this PC and sends it only to pathofexile.com for these leagues.", "этом ПК и отправляет только на pathofexile.com для этих лиг."),
	} {
		u.text(margin, sessionFieldY+42+i*22, w, 22, 5, dim, line, false)
	}
	var hint string
	hint, tint = tr("A new league is selected when you save", "Новая лига выбирается при сохранении"), uintptr(dim)
	if e := a.settings.leagueEditor; e.err != "" {
		hint, tint = e.err, red
	}
	u.text(margin, leagueButtons-40, w, 28, 5, tint, hint, false)
	button := func(x, w int, label string, bg, fg uintptr) {
		u.rounded(x, leagueButtons, w, 34, bg)
		u.text(x, leagueButtons, w, 34, 3, fg, label, true)
	}
	if a.hasSession {
		button(margin, 150, tr("Forget cookie", "Забыть cookie"), panel, red)
	}
	button(settingsAction-110, 100, tr("Cancel", "Отмена"), panel, white)
	button(settingsAction, 134, tr("Save", "Сохранить"), mint, dark)
}
