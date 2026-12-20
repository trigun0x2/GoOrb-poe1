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

func (a *application) applyLimitExtra() {
	extra := a.leagues.LimitExtra()
	if a.offerClient != nil {
		a.offerClient.SetLimitExtra(extra)
	}
	if a.exchange.client != nil {
		a.exchange.client.SetLimitExtra(extra)
	}
}

func (a *application) applyLeagues(p config.Leagues) {
	previous := a.leagues.Name()
	previousMode := a.leagues.Mode
	previousLimits := a.leagues.ShowRateLimit
	previousExtra := a.leagues.LimitExtra()
	p.Normalize(a.cfg.Leagues)
	a.leagues = p
	if previousExtra != p.LimitExtra() {
		a.applyLimitExtra()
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
		} else if previousMode != p.Mode {
			showMessage("GoOrb", a.language().Text("Could not save the default search mode. It will apply until you exit GoOrb.", "Не удалось сохранить режим поиска. Он будет действовать до выхода из GoOrb."), 0x30)
		} else if previousLimits != p.ShowRateLimit {
			showMessage("GoOrb", a.language().Text("Rate limit display changed for this session only.", "Отображение лимитов изменено только до выхода из GoOrb."), 0x30)
		} else if previousExtra != p.LimitExtra() {
			showMessage("GoOrb", a.language().Text("Extra time changed for this session only.", "Запас времени изменён только до выхода из GoOrb."), 0x30)
		}
	}
}
