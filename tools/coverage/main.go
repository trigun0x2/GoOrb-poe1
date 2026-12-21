// Command coverage audits a local catalog snapshot without contacting Trade.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
)

type table [][]string

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

type audit struct {
	reports map[string]table
	counts  map[string][2]int
}

func newAudit() *audit {
	a := &audit{reports: map[string]table{}, counts: map[string][2]int{}}
	for _, name := range []string{"missing-bases", "missing-uniques", "missing-translations", "missing-currency"} {
		a.reports[name] = table{{"kind", "key", "en", "ru", "reason"}}
	}
	for _, name := range []string{"missing-stats", "missing-trade-ids", "ambiguous-stats", "invalid-filters", "unverified-stats", "clipboard-loss", "unresolved-templates"} {
		a.reports[name] = table{{"source", "key", "context", "text", "ids", "reason"}}
	}
	return a
}
func (a *audit) add(name string, fields ...string) { a.reports[name] = append(a.reports[name], fields) }
func (a *audit) check(name string, ok bool) bool {
	v := a.counts[name]
	v[1]++
	if ok {
		v[0]++
	}
	a.counts[name] = v
	return ok
}

func read(path string) (table, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows table
	for line := range strings.Lines(string(data)) {
		rows = append(rows, strings.Split(strings.TrimRight(line, "\r\n"), "\t"))
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}
	return rows, nil
}

func loadCatalog(dir string) (map[string]table, error) {
	data, err := os.ReadFile(filepath.Join(dir, "summary.json"))
	if err != nil {
		return nil, err
	}
	var summary struct{ Counts map[string]int }
	if err = json.Unmarshal(data, &summary); err != nil {
		return nil, err
	}
	tables := map[string]table{}
	for name, fields := range map[string]string{
		"bases":        "metadata_id en ru class_id drop_level width height implicit_mods tags",
		"unique-names": "word_row en ru in_unique_stash_layout internal_name",
		"stats":        "stat_id is_local is_weapon_local is_scalable",
		"mods":         "mod_id name_en name_ru_raw generation domain level max_level type families tags",
		"ranges":       "mod_id slot stat_id min max",
		"descriptions": "source block stat_ids lang variant condition text format raw",
	} {
		path := name + ".tsv"
		rows, err := read(filepath.Join(dir, path))
		if err != nil {
			return nil, err
		}
		if !slices.Equal(rows[0], strings.Fields(fields)) || len(rows) < 2 || summary.Counts[path] != len(rows)-1 {
			return nil, fmt.Errorf("%s: wrong schema or record count", path)
		}
		for i, r := range rows[1:] {
			if len(r) != len(rows[0]) {
				return nil, fmt.Errorf("%s:%d: wrong column count", path, i+2)
			}
		}
		tables[name] = rows[1:]
	}
	return tables, nil
}

func (a *audit) names(c map[string]table) error {
	bases := map[string]bool{}
	uniques := map[string]bool{}
	for file, n := range map[string]int{"bases.txt": 1, "names-ru.tsv": 3} {
		rows, err := read(filepath.Join("internal/item", file))
		if err != nil {
			return err
		}
		for _, r := range rows {
			if len(r) < n {
				return fmt.Errorf("malformed %s", file)
			}
			if n == 1 {
				bases[r[0]] = true
			} else if r[0] == "UNIQUE" {
				uniques[r[2]] = true
			}
		}
	}
	byID := map[string]string{}
	seen := map[string]bool{}

	for _, r := range c["bases"] {
		id, en, ru := r[0], r[1], r[2]
		byID[id] = en
		if en == "" {
			continue
		}
		if !seen[en] {
			seen[en] = true
			if !a.check("Base names in bases.txt", bases[en]) {
				a.add("missing-bases", r[3], id, en, ru, "absent from bases.txt")
			}
		}
		a.translation("base", id, en, ru)
	}
	for _, r := range c["unique-names"] {
		if r[3] != "true" {
			continue
		}
		if !a.check("Stash uniques in dictionary", uniques[r[1]]) {
			a.add("missing-uniques", "unique", r[0], r[1], r[2], "absent from UNIQUE names")
		}
		a.translation("unique", r[0], r[1], r[2])
	}
	rows, err := read("internal/market/exchange.tsv")
	if err != nil {
		return err
	}
	for _, r := range rows {
		name := r[0]
		id := ""
		if len(r) > 1 {
			id = r[1]
		}
		reason := ""
		switch {
		case id == "":
			reason = "no history ID"
		case byID[id] == "":
			reason = "ID absent or unnamed in catalog"
		case byID[id] != name:
			reason = "catalog name: " + byID[id]
		case market.ExchangeItem(item.Item{Rarity: "Currency", Base: name}) != name || !market.HasHistoryID(name):
			reason = "exchange lookup failed"
		}
		if !a.check("Exchange name + metadata ID", reason == "") {
			a.add("missing-currency", "exchange", id, name, "", reason)
		}
	}
	return nil
}

func (a *audit) translation(kind, id, en, ru string) {
	text := "Класс предмета: Кольца\nРедкость: Обычный\n" + ru
	if kind == "unique" {
		text = "Класс предмета: Кольца\nРедкость: Уникальный\n" + ru + "\nGold Ring"
	}
	it, err := item.Parse(text)
	got := it.Base
	if kind == "unique" {
		got = it.Name
	}
	if !a.check("RU "+kind+" rows -> EN", ru != "" && en != "" && err == nil && got == en) {
		reason := "resolved: " + got
		if ru == "" {
			reason = "no RU name"
		} else if err != nil {
			reason = err.Error()
		}
		a.add("missing-translations", kind, id, en, ru, reason)
	}
}

func (a *audit) write(dir string) error {
	var summary strings.Builder
	fmt.Fprintf(&summary, "%-36s %8s %8s %8s %8s\n", "Local check", "Passed", "Total", "Gaps", "Rate")
	for _, name := range sortedKeys(a.counts) {
		v := a.counts[name]
		fmt.Fprintf(&summary, "%-36s %8d %8d %8d %7.2f%%\n", name, v[0], v[1], v[1]-v[0], 100*float64(v[0])/float64(v[1]))
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, name := range sortedKeys(a.reports) {
		rows := a.reports[name]
		var b strings.Builder
		for _, r := range rows {
			b.WriteString(strings.Join(r, "\t"))
			b.WriteByte('\n')
		}
		if err := os.WriteFile(filepath.Join(dir, name+".tsv"), []byte(b.String()), 0644); err != nil {
			return err
		}
		fmt.Fprintf(&summary, "%s.tsv: %d\n", name, len(rows)-1)
	}
	summary.WriteString("Local checks only. Trade availability and ID correctness are unverified. See docs/development.md.\n")
	fmt.Print(summary.String())
	return os.WriteFile(filepath.Join(dir, "summary.txt"), []byte(summary.String()), 0644)
}

func run(dir string) error {
	c, err := loadCatalog(dir)
	if err != nil {
		return err
	}
	a := newAudit()
	if err = a.names(c); err != nil {
		return err
	}
	if err = a.stats(c); err != nil {
		return err
	}
	if err = a.builtins(); err != nil {
		return err
	}
	return a.write("reports")
}

func main() {
	dir := flag.String("catalog", "", "local catalog directory")
	flag.Parse()
	if *dir == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
