package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/trade"
	"golang.org/x/sys/windows"
)

type leaguePrefs struct {
	Current  []string  `json:"current"`
	Updated  time.Time `json:"updated"`
	Selected string    `json:"selected,omitempty"`
}

func loadLeagues(path string, extra []string) leaguePrefs {
	fallback := leaguePrefs{Current: []string{"Conquerors of Wraeclast", "HC Conquerors of Wraeclast"}}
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
	f, err := os.CreateTemp(filepath.Dir(path), "goorb-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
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
	p.checkSelection(a.cfg.Leagues)
	a.leagues = p
	if previous != a.leagueName() {
		a.ui.finishEdit(false)
		a.generation++
		a.snapshot = nil
		a.resetPrices()
		a.ui.status = idleStatus
		a.redraw()
	}
	if err := a.leagues.save(a.leaguePath); err != nil {
		slog.Warn("league settings not saved", "error", err)
		if previous != a.leagueName() {
			windows.MessageBox(0, wide(a.language().Text("League selected for this session. Could not save leagues.json.", "Лига выбрана до выхода из программы. Не удалось сохранить leagues.json.")), wide("GoOrb"), 0x30)
		}
	}
}

func addMenuItem(menu, flags, id uintptr, label string) bool {
	label = strings.ReplaceAll(label, "&", "&&")
	ok, _, _ := appendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(wide(label))))
	return ok != 0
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
	const firstLeague = endCommands
	add(1, 0, "GoOrb    "+a.cfg.Hotkey)
	add(1, 0, tr("Game client · EN", "Клиент игры · RU"))
	if !a.demo {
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
	add(0, 2, tr("About / License", "О программе и лицензия"))
	add(0, 6, tr("Montserrat font license", "Лицензия шрифта Montserrat"))
	add(0, 3, tr("Exit", "Выход"))
	p := cursor()
	setForeground.Call(a.hwnd)
	id, _, _ := trackMenu.Call(menu, 0x102, uintptr(p.x), uintptr(p.y), 0, a.hwnd, 0)
	postMessage.Call(a.hwnd, 0, 0, 0)
	if !a.demo && id >= firstCommand && id < endCommands {
		a.selectCommand(id)
		return
	}
	if id >= firstLeague && id < firstLeague+uintptr(len(names)) {
		prefs := a.leagues
		prefs.Selected = names[id-firstLeague]
		a.applyLeagues(prefs)
		return
	}
	switch id {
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
