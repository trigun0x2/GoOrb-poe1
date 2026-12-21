package desktop

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/localfile"
)

type clientPrefs struct {
	Language item.Language `json:"language"`
}

// Localize only the browser destination. The API and offer cache share one URL.
func browserTradeLink(link string, lang item.Language) string {
	if lang == item.Russian {
		if path, ok := strings.CutPrefix(link, "https://www.pathofexile.com/"); ok {
			return "https://ru.pathofexile.com/" + path
		}
	}
	return link
}

// The first paint happens before we save a newly detected language.
// Menus and errors without an item use the last valid client language.
func (a *application) language() item.Language {
	if a.parent != nil && a.ui.stash != nil {
		return a.parent.clientLanguage
	}
	if lang := a.ui.search.Item.Language; lang != "" {
		return lang
	}
	if a.clientLanguage == item.Russian {
		return item.Russian
	}
	return item.English
}

func loadLanguage(path string) item.Language {
	data, err := os.ReadFile(path)
	var prefs clientPrefs
	if err != nil || json.Unmarshal(data, &prefs) != nil || prefs.Language != item.Russian && prefs.Language != item.English {
		return ""
	}
	return prefs.Language
}

func (a *application) rememberLanguage(lang item.Language) {
	if a.demo || a.configDir == "" || lang == a.clientLanguage || lang == "" {
		return
	}
	a.clientLanguage = lang
	a.refreshSettingsLanguage()
	if a.hwnd != 0 {
		a.priceTooltip()
		trayIcon.Call(1, uintptr(unsafe.Pointer(&a.tray)))
	}
	path := filepath.Join(a.configDir, "client.json")
	if err := localfile.WriteJSON(path, clientPrefs{lang}); err != nil {
		slog.Warn("client language not saved", "error", err)
	}
}

var ruSource = strings.NewReplacer(
	" / Prefix", " пр.", " / Suffix", " суф.",
	"explicit", "Явное", "implicit", "Собственное", "crafted", "Рем.", "fractured", "Раск.", "desecrated", "Очер.", "rune", "Руна", "enchant", "Чары",
	"Prefix", "Префикс", "Suffix", "Суффикс",
)
