package desktop

import (
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/localfile"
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
		a.ui.finishEdit(false)
		a.generation++
		a.resetQuery()
		a.ui.status = idleStatus
		a.redraw()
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
	leagueFieldY      = 150
	leagueFieldHeight = 210
	leagueButtons     = leagueFieldY + leagueFieldHeight + 44
)

type leagueEditor struct {
	field uintptr
	err   string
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
	if e.field == 0 {
		s.closeEditor()
		showMessage("GoOrb", a.language().Text("Editor unavailable", "Не удалось открыть редактор"), 0x30)
		return
	}
	setFocus.Call(e.field)
	end := uintptr(utf16Len(value))
	sendMessage.Call(e.field, 0xb1, end, end)
}

// Save the list and switch to the first added league.
func (a *application) saveLeagueEditor() {
	e := a.settings.leagueEditor
	names, err := config.CustomLeagues(strings.Split(editorText(e.field), "\n"))
	if err != nil {
		e.err = a.language().Text("Up to 16 names, 100 characters each, without / \\ ? #", "До 16 названий, каждое до 100 знаков, без / \\ ? #")
		a.settings.redraw()
		return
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
	if h != a.settings.leagueEditor.field && h != a.settings.hwnd {
		return false
	}
	switch {
	case key == vkEscape:
		a.settings.closeEditor()
	case key == vkEnter && pressed(0x11):
		a.saveLeagueEditor()
	case key == vkTab:
		setFocus.Call(a.settings.leagueEditor.field)
	default:
		return false
	}
	return true
}

func (a *application) clickLeagueEditor(x, y int) {
	switch {
	case x < margin || x >= settingsWidth-margin:
	case y >= leagueFieldY && y < leagueFieldY+leagueFieldHeight:
		setFocus.Call(a.settings.leagueEditor.field)
	case y < leagueButtons || y >= leagueButtons+34:
	case x >= settingsAction:
		a.saveLeagueEditor()
	case x >= settingsAction-110 && x < settingsAction-10:
		a.settings.closeEditor()
	}
}

func (a *application) drawLeagueEditor() {
	u := &a.settings.canvas
	tr := a.language().Text
	w := settingsWidth - 2*margin
	u.text(margin, 43, w, 32, 1, gold, tr("Private leagues", "Частные лиги"), false)
	u.text(margin, 79, w, 24, 5, dim, tr("Copy the exact name from the trade site, e.g. My League (PL12345).", "Точное название с сайта торговли, например My League (PL12345)."), false)
	u.text(margin, 120, w, 24, 3, dim, tr("League names  ·  one per line", "Названия лиг  ·  по одному на строку"), false)
	u.rounded(margin, leagueFieldY, w, leagueFieldHeight, lineColor)
	u.rounded(margin+1, leagueFieldY+1, w-2, leagueFieldHeight-2, panel)
	hint, tint := tr("A new league is selected when you save  ·  Ctrl+Enter", "Новая лига выбирается при сохранении  ·  Ctrl+Enter"), uintptr(dim)
	if e := a.settings.leagueEditor; e.err != "" {
		hint, tint = e.err, red
	}
	u.text(margin, leagueButtons-37, w, 28, 5, tint, hint, false)
	u.rounded(settingsAction-110, leagueButtons, 100, 34, panel)
	u.text(settingsAction-110, leagueButtons, 100, 34, 3, white, tr("Cancel", "Отмена"), true)
	u.rounded(settingsAction, leagueButtons, 134, 34, mint)
	u.text(settingsAction, leagueButtons, 134, 34, 3, dark, tr("Save", "Сохранить"), true)
}
