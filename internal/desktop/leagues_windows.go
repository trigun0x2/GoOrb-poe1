package desktop

import (
	"log/slog"
	"path/filepath"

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
