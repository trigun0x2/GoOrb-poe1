package trade

import (
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func componentSearch(t *testing.T, text string) Search {
	t.Helper()
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nAudit\nGold Ring\n--------\n{ Prefix Modifier }\n" + text)
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	var rows []Row
	for _, r := range s.Rows {
		if r.Local() {
			if r.Enabled || !r.Numeric() {
				t.Fatal(r)
			}
			r.Enabled = true
			rows = append(rows, r)
		}
	}
	if len(rows) < 2 {
		t.Fatal(s.Rows)
	}
	s.Rows = rows
	return s
}

func componentLot(lines ...string) Listing {
	x := Listing{Online: true, Instant: true}
	it := offerItem{BaseType: "Gold Ring", Rarity: "Rare"}
	for _, line := range lines {
		it.ExplicitMods = append(it.ExplicitMods, modLine{Description: line})
	}
	x.setItem(it)
	return x
}

func TestRepeatedComponentRetainsBothBounds(t *testing.T) {
	const low = "5% chance for Recouped Life or Mana to have 20% increased Recoup Speed"
	const high = "10% chance for Recouped Life or Mana to have 20% increased Recoup Speed"
	for _, text := range []string{high + "\n{ Suffix Modifier }\n" + low, low + "\n{ Suffix Modifier }\n" + high} {
		s := componentSearch(t, text)
		lots := []Listing{componentLot(low), componentLot(high)}
		if len(s.Rows) != 4 || len(s.Refine(lots[:1])) != 0 || len(s.Refine(lots)) != 1 || len(s.Match(lots)) != 1 {
			t.Fatal("expected only the 10% roll to match", text)
		}
		s.SetBounds(BoundExact)
		if len(s.Refine(lots)) != 0 {
			t.Fatal("incompatible exact bounds matched")
		}
	}
}

func TestLocalBoundsAndCache(t *testing.T) {
	const text = "10% chance for Recouped Life or Mana to have 20% increased Recoup Speed"
	s := componentSearch(t, "10(5-15)% chance for Recouped Life or Mana to have 20(10-30)% increased Recoup Speed")
	s.SetBounds(BoundSuggested)
	a, b := &s.Rows[0], &s.Rows[1]
	if a.Min != "9" || b.Min != "18" || a.ColumnKey() == b.ColumnKey() || a.Range == nil || *a.Range != [2]float64{5, 15} {
		t.Fatal(s.Rows)
	}
	link, err := s.URL("Standard")
	if err != nil {
		t.Fatal(err)
	}
	s.SetBounds(BoundExact)
	data, err := s.Payload()
	if err != nil || strings.Count(string(data), "explicit.stat_1356088065") != 1 || !strings.Contains(string(data), `"value":{}`) {
		t.Fatal(err, string(data))
	}
	low := strings.Replace(text, "20%", "12%", 1)
	other := strings.Replace(text, "10%", "8%", 1)
	lots := []Listing{componentLot(low), componentLot(text), componentLot(low, other)}
	for _, matches := range [][]Listing{s.Match(lots), s.Refine(lots)} {
		if len(matches) != 1 {
			t.Fatal(len(matches))
		}
		if v, ok := matches[0].Roll(*b); !ok || b.RollText(v) != "20%" {
			t.Fatal(v, ok)
		}
	}
	b.Min = "12"
	if next, err := s.URL("Standard"); err != nil || next != link || len(s.Refine(lots)) != 3 {
		t.Fatal(err, next)
	}
	if v, _ := lots[0].Roll(*b); v != 12 {
		t.Fatal("cached listing changed")
	}
	b.Min = "21"
	if _, err := s.Payload(); err == nil || len(s.Refine(lots)) != 0 {
		t.Fatal("invalid bounds")
	}
}

func TestLocalParameterIdentity(t *testing.T) {
	for _, tc := range []struct {
		text, match, miss string
		values            []float64
	}{
		{"Gain Redblade Ferocity for 3 seconds when your Warcry counts at least 12 Power", "Gain Redblade Ferocity for 3 seconds when your Warcry counts at least 12 Power", "Gain Redblade Ferocity for 12 seconds when your Warcry counts at least 3 Power", []float64{3, 12}},
		{"You can only Socket 2 Ruby and 3 Emerald Jewels in this item", "Вы можете вставить только 2 рубиновых и 3 изумрудных самоцвета в этом предмете", "You can only Socket 2 Ruby and 3 Sapphire Jewels in this item", []float64{2, 3}},
		{"Has 1 to 5 Fire damage, 2 to 7 per Boss's Face Broken", "Has 1 to 5 Fire damage, 2 to 7 per Boss's Face Broken", "Has 1 to 5 Physical damage, 2 to 7 per Boss's Face Broken", []float64{1, 5, 2, 7}},
		{"Gain Guard equal to 100% of Current Runic Ward for 5 seconds when Effect ends", "Gain Guard equal to Current Runic Ward for 5 seconds when Effect ends", "Gain Guard equal to 90% of Current Runic Ward for 5 seconds when Effect ends", []float64{100, 5}},
		{"Gain 1.5% increased Critical Hit Chance each second, up to 30%. This Critical Hit Chance is lost whenever you Critically Hit", "Gain 1.5% increased Critical Hit Chance each second, up to 30%. This Critical Hit Chance is lost whenever you Critically Hit", "Gain 1.6% increased Critical Hit Chance each second, up to 30%. This Critical Hit Chance is lost whenever you Critically Hit", []float64{1.5, 30}},
	} {
		s := componentSearch(t, tc.text)
		s.SetBounds(BoundExact)
		hits := s.Refine([]Listing{componentLot(tc.miss), componentLot(tc.match)})
		if len(hits) != 1 || len(s.Rows) != len(tc.values) {
			t.Fatalf("%s: %d hits, %d rows", tc.text, len(hits), len(s.Rows))
		}
		for i, r := range s.Rows {
			if v, ok := hits[0].Roll(r); !ok || v != tc.values[i] {
				t.Fatal(r.Label, v, ok)
			}
		}
	}
}
