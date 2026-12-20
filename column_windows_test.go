package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestListingColumn(t *testing.T) {
	raw, err := os.ReadFile("internal/item/testdata/mageblood.txt")
	if err != nil {
		t.Fatal(err)
	}
	parse := func(text string) trade.Search {
		t.Helper()
		it, err := item.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return trade.New(it)
	}
	a := application{leaguePath: filepath.Join(t.TempDir(), "leagues.json")}
	u := &a.ui
	*u = overlay{dpi: 96, box: rect{Right: width, Bottom: 960}, search: parse(string(raw))}
	u.arrangeFilters()
	pin := &application{parent: &a}
	pin.ui.search = parse(string(raw))
	a.pins = map[uintptr]*application{1: pin}
	const effect = "explicit.stat_3874491706"
	const charms = "implicit.stat_1416292992"
	click := func(key string, x int, right bool) *trade.Row {
		t.Helper()
		for _, l := range u.lines {
			r := &u.search.Rows[l.index]
			if r.ColumnKey() == key {
				a.clickFilter(x, l.top+25, right)
				return r
			}
		}
		t.Fatalf("no visible row for %s", key)
		return nil
	}
	var offer trade.OfferDetails
	offer.Price.Currency, offer.Price.Amount, offer.Account.Name = "divine", 450, "Example"
	for _, value := range []int{25, 32, 46, 0} {
		lot, ok := offer.OnlineOffer([]byte(fmt.Sprintf(`{"explicitMods":[{
			"description":"All [MagesLegacy|Mage's Legacies] have %d%% increased effect per duplicate [MagesLegacy|Mage's Legacy] you have",
			"domain":"explicit","hash":"stat.explicit.stat_3874491706","mods":[{"magnitudes":[{"min":"25","max":"50"}]}]
		}]}`, value)), "")
		if !ok {
			t.Fatal("missing listing")
		}
		a.prices.hits = append(a.prices.hits, lot)
	}
	u.compared = &a.prices.hits[1]
	a.cancelOffers = func() { t.Fatal("cancelled in-flight request") }
	before, err := u.search.Payload()
	if err != nil {
		t.Fatal(err)
	}
	const boxX = margin + 12
	click(effect, labelLeft+5, true)
	if u.column != nil {
		t.Fatal("right click outside the checkbox chose a column")
	}
	r := click(effect, boxX, true)
	if u.column != r || pin.ui.column == nil || pin.ui.column.ColumnKey() != effect {
		t.Fatal("missing selection on panel or pin")
	}
	for i, want := range []string{"25%", "32%", "46%", "0%"} {
		v, ok := a.prices.hits[i].Roll(*r)
		if !ok || r.RollText(v) != want {
			t.Fatalf("listing %d: %v, %v, want %s", i, v, ok, want)
		}
	}
	if _, ok := (trade.Listing{}).Roll(*r); ok {
		t.Fatal("missing roll reported as zero")
	}
	restart := application{leaguePath: a.leaguePath}
	restart.loadColumns()
	restart.ui.search = parse(`Класс предмета: Пояса
Редкость: Уникальный
Волшебная кровь
Пояс для флаконов
--------
{ Уникальное свойство }
32(25-50)% усиление эффекта всех Наследий волшебника за каждый имеющийся у вас дубликат Наследий волшебника`)
	restart.restoreColumn()
	if c := restart.ui.column; c == nil || c.ColumnKey() != effect || c.Original() != 32 {
		t.Fatalf("restore across languages: %+v", restart.ui.search)
	}
	restart.ui.search = u.search
	restart.ui.search.Item.Name = "Different unique"
	restart.restoreColumn()
	if restart.ui.column != nil {
		t.Fatal("applied Mageblood preference to another unique")
	}
	second := click(charms, boxX, true)
	if u.column != second || second.Enabled || len(a.columns) != 1 || second.RollText(2) != "2" {
		t.Fatal("failed to switch to unchecked charm slots")
	}
	after, err := u.search.Payload()
	if err != nil || !bytes.Equal(before, after) || len(a.prices.hits) != 4 || u.compared != &a.prices.hits[1] || a.offerSeq != 0 {
		t.Fatal("changing the column affected the search or comparison", err)
	}
	a.cancelOffers = nil
	click(charms, boxX, false)
	if !second.Enabled || u.column != second {
		t.Fatal("left click must only change filtering")
	}
	click(charms, boxX, true)
	restart.loadColumns()
	if u.column != nil || pin.ui.column != nil || len(restart.columns) != 0 || !second.Enabled {
		t.Fatal("selection not cleared independently of filter")
	}
}

func TestBaseColumn(t *testing.T) {
	it, err := item.Parse(swordRU)
	if err != nil {
		t.Fatal(err)
	}
	a := application{}
	a.ui.search = trade.New(it)
	for i := range a.ui.search.Rows {
		r := &a.ui.search.Rows[i]
		if r.ColumnKey() == "pdps" {
			if got := r.RollText(214.5); got != "214.5" {
				t.Fatal(got)
			}
			a.toggleColumn(r)
		}
	}
	a.ui.search.Item.Name = "Another rare name"
	a.restoreColumn()
	if a.ui.column == nil {
		t.Fatal("preference lost for same base")
	}
	a.ui.search.Item.Base = "Other base"
	a.restoreColumn()
	if a.ui.column != nil {
		t.Fatal("preference leaked to different base")
	}
	if (trade.Row{}).ColumnKey() != "" {
		t.Fatal("non-numeric row has a column")
	}
}
