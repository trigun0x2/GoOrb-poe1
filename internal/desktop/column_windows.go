package desktop

import (
	"encoding/json"
	"log/slog"
	"maps"
	"os"
	"path/filepath"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/localfile"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const columnYellow = 0xffd857

// The parser canonicalizes translated names. Generated rare names and
// individual rolls should not create separate preferences.
func columnItem(it item.Item) string {
	if it.Rarity == "Unique" && it.Name != "" {
		return "unique:" + it.Name
	}
	return "base:" + it.Base
}

func (a *application) columnPath() string {
	return filepath.Join(a.configDir, "columns.json")
}

func (a *application) loadColumns() {
	data, err := os.ReadFile(a.columnPath())
	if os.IsNotExist(err) {
		return
	}
	var choices map[string]string
	if err != nil || len(data) > 2<<20 || json.Unmarshal(data, &choices) != nil {
		slog.Warn("cannot load listing columns")
		return
	}
	a.columns = choices
}

func (a *application) restoreColumn() {
	u := &a.ui
	u.column = nil
	key := a.root().columns[columnItem(u.search.Item)]
	if key == "" {
		return
	}
	for i := range u.search.Rows {
		if r := &u.search.Rows[i]; r.ColumnKey() == key {
			u.column = r
			return
		}
	}
}

// Purely local display preference. Keep filters, the current result set,
// any in-flight request, and the open comparison card untouched.
func (a *application) toggleColumn(r *trade.Row) {
	key := r.ColumnKey()
	if key == "" {
		return
	}
	root := a.root()
	name := columnItem(a.ui.search.Item)
	next := maps.Clone(root.columns)
	if next == nil {
		next = make(map[string]string)
	}
	if a.ui.column == r {
		delete(next, name)
		r = nil
	} else {
		next[name] = key
	}
	if !root.demo && root.configDir != "" {
		if err := localfile.WriteJSON(root.columnPath(), next); err != nil {
			slog.Warn("cannot save listing column", "error", err)
			root.notify("GoOrb", a.language().Text("Could not save the selected property.", "Не удалось сохранить выбранное свойство."), 2, nil) // NIIF_WARNING
			return
		}
	}
	root.columns = next
	a.ui.column = r
	root.redraw()
	for _, pin := range root.pins {
		if columnItem(pin.ui.search.Item) == name {
			pin.restoreColumn()
			pin.redraw()
		}
	}
}
