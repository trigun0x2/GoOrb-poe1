package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func (a *audit) lost(it item.Item, source, key, context, kind, text, reason string) bool {
	kind = strings.TrimPrefix(kind, "weapon.")
	mod := it.ParseMod(text, item.Mod{Kind: kind})
	if len(mod.IDs) == 0 {
		return false
	}
	a.add("clipboard-loss", source, key, context, text, strings.Join(mod.IDs, ","), reason)
	return true
}

func probe(context, text, lang string) (item.Item, string) {
	header := "Item Class: Rings\nRarity: Rare\nAudit\nGold Ring"
	group, kind, ok := strings.Cut(context, ".")
	if !ok {
		kind = context
	}
	if group == "weapon" {
		header = "Item Class: Two Hand Swords\nRarity: Rare\nAudit\nLion Sword"
	}
	if lang == "ru" {
		header = strings.NewReplacer("Item Class:", "Класс предмета:", "Rarity: Rare", "Редкость: Редкий", "Rarity: Unique", "Редкость: Уникальный").Replace(header)
	}
	it, err := item.Parse(header + "\n--------\n{ Prefix Modifier " + kind + " }\n" + text)
	if err != nil {
		return it, err.Error()
	}
	if len(it.Mods) != 1 || it.Mods[0].Kind != kind {
		return it, "expected one " + kind + " modifier"
	}
	if len(it.Mods[0].IDs) == 0 {
		return it, "no resolved ID"
	}
	return it, ""
}

// Check the actual serialized group, not just Row.Available. Select only the
// source row so a pseudo filter cannot hide a missing modifier.
func checkFilter(it item.Item, expected []string) string {
	s := trade.New(it)
	s.SetBounds(trade.BoundExact)
	m := it.Mods[0]
	for i := range s.Rows {
		r := &s.Rows[i]
		r.Enabled = r.Kind == m.Kind && r.SourceText == m.Raw
	}
	data, err := s.Payload()
	if err != nil {
		return err.Error()
	}
	var payload struct {
		Query struct {
			Stats []struct {
				Filters []struct {
					ID    string
					Value struct{ Min, Max *float64 }
				}
			}
		}
	}
	if err = json.Unmarshal(data, &payload); err != nil {
		return err.Error()
	}
	var ids []string
	for _, g := range payload.Query.Stats {
		for _, f := range g.Filters {
			ids = append(ids, f.ID)
			if m.Value != nil {
				v := *m.Value
				if m.Invert {
					v = -v
				}
				if f.Value.Min == nil || f.Value.Max == nil || *f.Value.Min != v || *f.Value.Max != v {
					return fmt.Sprintf("expected exact bounds %g", v)
				}
			}
		}
	}
	if !slices.Equal(ids, expected) {
		return "serialized IDs: " + strings.Join(ids, ",")
	}
	return ""
}

func (a *audit) builtins() error {
	seen := map[string]bool{}
	for _, name := range []string{"stats.tsv"} {
		rows, err := read("internal/item/" + name)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if len(r) != 5 || r[3] == "" {
				return fmt.Errorf("invalid %s record: %q", name, r)
			}
			key := r[1] + "\t" + r[0]
			if seen[key] {
				a.add("ambiguous-stats", name, r[0], r[1], r[0], r[3], "duplicate dictionary key")
			}
			seen[key] = true
			text := strings.ReplaceAll(r[0], "#", "12")
			it, reason := probe(r[1], text, "en")
			if reason != "" {
				if !a.lost(it, name, r[0], r[1], r[1], text, reason) {
					a.add("unresolved-templates", name, r[0], r[1], text, r[3], reason)
				}
			} else if reason = checkFilter(it, strings.Split(r[3], ",")); reason != "" {
				a.add("invalid-filters", name, r[0], r[1], text, r[3], reason)
			}
			a.check("Embedded roundtrip "+r[1], reason == "")
			a.check("Embedded roundtrip total", reason == "")
		}
	}
	return nil
}
