package trade

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestFractionalBounds(t *testing.T) {
	for _, v := range []float64{2.35, 4.75, -4.75, 9.99} {
		if lo, hi := RoundBound(v, 0, true, false), RoundBound(v, 0, true, true); lo != v || hi != v {
			t.Errorf("%g changed to %g..%g", v, lo, hi)
		}
	}
	if RoundBound(4.75, 0.475, true, false) != 4.27 || RoundBound(4.75, 0.475, true, true) != 5.23 {
		t.Fatal("fractional interval must round outwards")
	}
}

func TestMageblood(t *testing.T) {
	raw, err := os.ReadFile("../item/testdata/mageblood.txt")
	if err != nil {
		t.Fatal(err)
	}
	it, err := item.Parse(string(raw))
	if err != nil || len(it.Mods) != 7 {
		t.Fatal(it, err)
	}
	s := New(it)
	data, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	q := string(data)
	for _, part := range []string{`"name":"Mageblood"`, `"type":"Utility Belt"`, `"type":"count","value":{"min":1}`, `"explicit.stat_3874491706","value":{"min":25}`} {
		if !strings.Contains(q, part) {
			t.Fatalf("missing %s in %s", part, q)
		}
	}
	for _, id := range []string{"13", "8", "11"} {
		if strings.Count(q, legacyPrefix+id+`"`) != 2 || !strings.Contains(q, legacyPrefix+id+`","value":{"min":2}`) {
			t.Fatal(q)
		}
	}
	if strings.Contains(q, "implicit.") || strings.Contains(q, "ilvl") || strings.Contains(q, "450") || strings.Contains(q, "(...)") {
		t.Fatal(q)
	}
	s.Rows[1].Enabled = true
	manual, err := s.Payload()
	if err != nil || !strings.Contains(string(manual), `"implicit.stat_1416292992","value":{"min":2}`) {
		t.Fatal("manual charm filter", string(manual), err)
	}
	s.Rows[1].Enabled = false
	var dup, silver *Row
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.key == duplicatesKey {
			dup = r
		}
		if r.Label == "Legacy of Silver  ×2" {
			silver = r
		}
	}
	if dup == nil || dup.Min != "1" || silver == nil || !silver.Enabled || silver.Min != "" {
		t.Fatal(s.Rows)
	}
	makeBelt := func(fourth string) Listing {
		x := Listing{Online: true}
		x.setItem(offerItem{Name: it.Name, BaseType: it.Base, Rarity: it.Rarity,
			ImplicitMods: []modLine{{Description: "Has 2 Charm Slots"}},
			ExplicitMods: []modLine{
				{Description: "Legacy of Sulphur"}, {Description: "Legacy of Quicksilver"},
				{Description: "Legacy of Silver", Hash: "explicit.stat_264262054"},
				{Description: fourth}, {Description: "All Mage's Legacies have 25% increased effect per duplicate Mage's Legacy you have"},
			}})
		return x
	}
	lots := []Listing{makeBelt("Legacy of Silver"), makeBelt("Legacy of Sulphur"), makeBelt("Legacy of Ruby")}
	if hits := s.Match(lots); len(hits) != 2 {
		t.Fatal(hits)
	}
	s.SetBounds(BoundExact)
	if hits := s.Match(lots); len(hits) != 1 || hits[0].values[legacyPrefix+"11"] == nil || *hits[0].values[legacyPrefix+"11"] != 2 {
		t.Fatal(hits)
	}
	if data, err = s.Payload(); err != nil || !strings.Contains(string(data), legacyPrefix+`11","value":{"max":2,"min":2}`) {
		t.Fatal(string(data), err)
	}
	s.SetBounds(BoundSuggested)
	dup.Min = "2"
	if _, err := s.Payload(); err == nil {
		t.Fatal("three types and two duplicates exceed four slots")
	}
	dup.Enabled = false
	if hits := s.Match(lots); len(hits) != 3 {
		t.Fatal(hits)
	}
	for _, text := range []string{"Наследие - Серебро(...) — Неизменяемое значение", "Legacy of Silver(Amethyst-Topaz) — Unscalable Value"} {
		m := item.ParseMod(text, item.Mod{Kind: "explicit"})
		if len(m.IDs) != 1 || m.IDs[0] != legacyPrefix+"11" {
			t.Fatal(m)
		}
	}
}

func TestExceptionalVest(t *testing.T) {
	raw, err := os.ReadFile("../item/testdata/exceptional-vest.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		strings.Replace(string(raw), "Sockets: S S S", "Sockets: S S S ", 1),
		"Класс предмета: Нательные доспехи\nРедкость: Обычный\nОбразцовый нагрудник ловкача\n--------\nГнёзда: S S S",
	} {
		it, err := item.Parse(text)
		if err != nil || it.Sockets != 3 || it.Base != "Slipstrike Vest" || it.DisplayBase == it.Base {
			t.Fatal(it, err)
		}
		s := New(it)
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), `"type":"Slipstrike Vest"`) ||
			!strings.Contains(string(body), `"equipment_filters":{"filters":{"rune_sockets":{"min":3}}}`) ||
			strings.Contains(string(body), "Exceptional") {
			t.Fatal(string(body), err)
		}
		var rows []Listing
		for _, n := range []int{2, 3} {
			lot := Listing{Online: true}
			lot.setItem(offerItem{BaseType: it.Base, Rarity: it.Rarity, Ilvl: it.Level, Sockets: make([]json.RawMessage, n)})
			rows = append(rows, lot)
		}
		if got := s.Match(rows); len(got) != 1 || *got[0].values["rune_sockets"] != 3 {
			t.Fatal("failed to distinguish 2 and 3 sockets")
		}
		for i := range s.Rows {
			if s.Rows[i].ColumnKey() == "rune_sockets" {
				s.Rows[i].Enabled = false
			}
		}
		if len(s.Match(rows)) != 2 {
			t.Fatal("manual deselection ignored")
		}
	}
}

func TestNormalPreset(t *testing.T) {
	for _, n := range []int{1, 2, 3} {
		it := item.Item{Class: "Body Armours", Base: "Slipstrike Vest", Level: 81, Sockets: n, Rarity: "Normal"}
		s := New(it)
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), `"rarity":{"option":"normal"}`) ||
			!strings.Contains(string(body), `"ilvl":{"min":81}`) ||
			!strings.Contains(string(body), fmt.Sprintf(`"rune_sockets":{"min":%d}`, n)) {
			t.Fatal(string(body), err)
		}
		s.LevelRow().Enabled = false
		body, err = s.Payload()
		if err != nil || strings.Contains(string(body), "ilvl") {
			t.Fatal(string(body), err)
		}
	}
	s := New(item.Item{Base: "Slipstrike Vest", Rarity: "Normal"})
	if s.LevelRow() != nil || len(s.Rows) != 0 {
		t.Fatal("missing values should not create filters", s.Rows)
	}
}

func TestSocketPreset(t *testing.T) {
	for _, tc := range []struct {
		class string
		count int
		want  bool
	}{
		{"Body Armours", 2, false}, {"Body Armours", 3, true},
		{"Bows", 2, false}, {"Bows", 3, true}, {"Two Hand Swords", 3, true},
		{"Helmets", 1, false}, {"Helmets", 2, true}, {"Wands", 2, true},
	} {
		it := item.Item{Class: tc.class, Rarity: "Rare", Sockets: tc.count}
		if socketsSelected(it) != tc.want {
			t.Error(tc)
		}
		it.Corrupted = true
		if !socketsSelected(it) {
			t.Error("corrupted", tc)
		}
	}
}

func TestRarityFilter(t *testing.T) {
	s := New(item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Rare", Name: "Generated name", Level: 82})
	if s.Rarity != NonUnique {
		t.Fatal("rare preset", s.Rarity)
	}
	s.SameBase = true
	s.LevelRow().Enabled = true
	var lots []Listing
	for _, rarity := range []string{"Normal", "Magic", "Rare", "Unique"} {
		x := Listing{Online: true}
		x.setItem(offerItem{BaseType: s.Item.Base, Rarity: rarity, Ilvl: 82})
		lots = append(lots, x)
	}
	for _, tc := range []struct {
		rarity Rarity
		want   string
		count  int
	}{
		{AnyRarity, "", 4}, {NonUnique, "nonunique", 3}, {Normal, "normal", 1}, {Magic, "magic", 1}, {Rare, "rare", 1}, {Unique, "unique", 1},
	} {
		s.Rarity = tc.rarity
		body, err := s.Payload()
		if err != nil || strings.Contains(string(body), `"name":`) || !strings.Contains(string(body), `"ilvl":{"min":82}`) ||
			strings.Contains(string(body), `"rarity":`) != (tc.want != "") ||
			tc.want != "" && !strings.Contains(string(body), `"rarity":{"option":"`+tc.want+`"}`) {
			t.Fatal(tc, string(body), err)
		}
		got := s.Match(lots)
		if len(got) != tc.count || tc.count == 1 && !strings.EqualFold(got[0].rarity, tc.want) {
			t.Fatal(tc, got)
		}
	}
}

func TestUniqueRaritySwitch(t *testing.T) {
	s := New(item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Unique", Name: "Named Ring"})
	lots := []Listing{
		{Online: true, base: "Ruby Ring", rarity: "Unique", name: "Named Ring"},
		{Online: true, base: "Ruby Ring", rarity: "Unique", name: "Another Ring"},
		{Online: true, base: "Ruby Ring", rarity: "Normal"},
	}
	for _, tc := range []struct {
		rarity Rarity
		named  bool
		count  int
	}{
		{s.Rarity, true, 1}, {AnyRarity, false, 3}, {Normal, false, 1}, {Unique, true, 1},
	} {
		s.Rarity = tc.rarity
		b, err := s.Payload()
		if err != nil || strings.Contains(string(b), `"name":"Named Ring"`) != tc.named || len(s.Match(lots)) != tc.count || s.Item.Rarity != "Unique" {
			t.Fatal(tc, string(b), err)
		}
	}
	for _, kind := range []string{"Gem", "Currency"} {
		s := New(item.Item{Base: "Example", Rarity: kind})
		b, err := s.Payload()
		if err != nil || s.CanFilterRarity() || strings.Contains(string(b), `"rarity"`) {
			t.Fatal(kind, string(b), err)
		}
	}
}

func TestEquipmentScope(t *testing.T) {
	s := New(item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Rare", Level: 82})
	r := s.LevelRow()
	if r == nil || r.Enabled || r.Min != "82" || s.SameBase || s.Corruption != Uncorrupted {
		t.Fatal(s)
	}
	var lots []Listing
	for _, it := range []offerItem{
		{BaseType: "Ruby Ring", Rarity: "Rare", Ilvl: 81},
		{BaseType: "Gold Ring", Rarity: "Magic", Ilvl: 83},
		{BaseType: "Ruby Ring", Rarity: "Rare", Ilvl: 83, Corrupted: true},
		{BaseType: "Ruby Ring", Rarity: "Unique", Ilvl: 83},
		{BaseType: "Stellar Amulet", Rarity: "Rare", Ilvl: 83},
	} {
		x := Listing{Online: true}
		x.setItem(it)
		lots = append(lots, x)
	}
	if got := s.Match(lots); len(got) != 2 {
		t.Fatal(got)
	}
	r.Enabled = true
	if got := s.Match(lots); len(got) != 1 || got[0].base != "Gold Ring" {
		t.Fatal(got)
	}
	s.SameBase = true
	if got := s.Match(lots); len(got) != 0 {
		t.Fatal(got)
	}
	s.Corruption = Corrupted
	if got := s.Match(lots); len(got) != 1 || !got[0].corrupted {
		t.Fatal(got)
	}
	s.Corruption = AnyCorruption
	r.Enabled = false
	if got := s.Match(lots); len(got) != 2 {
		t.Fatal(got)
	}
}

func TestImplicitSourceOptIn(t *testing.T) {
	for _, it := range []item.Item{
		{Class: "Belts", Rarity: "Rare"},
		{Class: "Belts", Rarity: "Unique", Name: "Example"},
		{Class: "Relics", Rarity: "Magic"},
		{Class: "Tablets", Rarity: "Rare"},
	} {
		it.Base = "Test Base"
		it.Mods = []item.Mod{item.ParseMod("Has 2(1-2) Charm Slots", item.Mod{Kind: "implicit"}), item.ParseMod("+25(20-28)% to Fire Resistance", item.Mod{Kind: "implicit"})}
		s := New(it)
		for _, mode := range []BoundMode{BoundMin, BoundSuggested, BoundMax, BoundExact} {
			s.SetBounds(mode)
			body, err := s.Payload()
			if err != nil || s.Rows[0].Enabled || s.Rows[1].Enabled || strings.Contains(string(body), "implicit.") || strings.Contains(string(body), totalElemental) != (it.Rarity == "Rare" && it.Class == "Belts") {
				t.Fatal(it.Class, it.Rarity, s.Rows, string(body), err)
			}
		}
		s.Rows[0].Enabled = true
		s.SetBounds(BoundSuggested)
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), "implicit.stat_1416292992") {
			t.Fatal("manual choice lost", string(body), err)
		}
	}
}

func TestInitialTotals(t *testing.T) {
	it, err := item.Parse("Item Class: Rings\nRarity: Rare\nName\nGold Ring\n--------\n+100 to maximum Life\n+20 to Strength\n+10% to all Elemental Resistances\n+20% to Fire Resistance\n+30% to Chaos Resistance")
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	q, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{totalLife + `","value":{"min":140}`, totalElemental + `","value":{"min":50}`, totalChaos + `","value":{"min":30}`, `"rarity":{"option":"nonunique"}`} {
		if !strings.Contains(string(q), fragment) || strings.Contains(string(q), "explicit.stat") {
			t.Fatal(string(q))
		}
	}
}

func TestTierTotals(t *testing.T) {
	raw, err := os.ReadFile("../item/example.txt")
	if err != nil {
		t.Fatal(err)
	}
	it, err := item.Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	s.SetBounds(BoundSuggested)
	want := map[string][3]string{
		totalLife:   {"158", "150", "167"}, // life + 2 * strength
		totalMana:   {"62", "60", "69"},
		totalAllRes: {"28", "28", "28"}, totalLightning: {"39", "36", "40"}, totalElemental: {"102", "95", "103"}, // includes the 28% implicit
		totalStrength: {"32", "30", "34"},
	}
	for _, r := range s.Rows {
		if r.Kind != "pseudo" {
			if r.Enabled {
				t.Error("overlapping source filter", r)
			}
			continue
		}
		id := r.ids[0]
		if got := [3]string{format(r.Original()), r.Min, r.Default(true)}; got != want[id] || r.Max != "" || r.Enabled != (id == totalLife || id == totalElemental) {
			t.Error(id, got, r.Enabled)
		}
		delete(want, id)
	}
	if len(want) != 0 {
		t.Fatal("missing totals", want)
	}
}

func TestPresetTolerance(t *testing.T) {
	for _, tc := range []struct {
		class, rarity string
		corrupt       bool
		value         float64
		min           string
	}{
		{"Rings", "Rare", false, 100, "90"},
		{"Rings", "Unique", false, 100, "96"},
		{"Rings", "Unique", false, 120, "120"},
		{"Flasks", "Magic", false, 100, "98"},
		{"Tablets", "Magic", false, 100, "100"},
		{"Relics", "Rare", false, 100, "100"},
		{"Jewels", "Magic", false, 120, "120"},
		{"Jewels", "Magic", false, 100, "90"},
		{"Rings", "Magic", true, 100, "100"},
	} {
		m := item.Mod{IDs: []string{"explicit.stat_3299347043"}, Kind: "explicit", Better: 1, Value: &tc.value, Rolls: []item.Roll{{Value: tc.value, Range: &[2]float64{80, 120}}}}
		s := New(item.Item{Class: tc.class, Rarity: tc.rarity, Corrupted: tc.corrupt, Mods: []item.Mod{m}})
		s.SetBounds(BoundSuggested)
		for _, r := range s.Rows {
			if r.Min != tc.min || r.Max != "" {
				t.Errorf("%+v: %s %s..%s", tc, r.Kind, r.Min, r.Max)
			}
		}
	}
}

func TestPresetKeepsRawBounds(t *testing.T) {
	r := Row{ids: []string{"test"}, value: new(12.5), Range: &[2]float64{1.25, 12.5}, Better: 1}
	s := Search{Item: item.Item{Rarity: "Unique"}, Rows: []Row{r}}
	for range 3 {
		s.SetBounds(BoundSuggested)
		if s.Rows[0].Min != "12" || *r.Range != [2]float64{1.25, 12.5} {
			t.Fatal("changed perfect roll or tier", s.Rows[0])
		}
		s.SetBounds(BoundExact)
		if s.Rows[0].Min != "12.5" || s.Rows[0].Max != "12.5" {
			t.Fatal("exact mode lost fractional roll", s.Rows[0])
		}
	}
}

func TestFracturedTotalAndDefenceLimits(t *testing.T) {
	m := item.ParseMod("+120(80-120) to maximum Life", item.Mod{Kind: "fractured", Tier: 1})
	s := New(item.Item{Class: "Rings", Rarity: "Rare", Fractured: true, Mods: []item.Mod{m}})
	if len(s.Rows) != 2 || s.Rows[0].Min != "120" || s.Rows[1].Min != "120" || !s.Rows[1].Enabled {
		t.Fatal("perfect fractured T1 must be preserved in the total", s.Rows)
	}
	// 150 base + 50 flat, doubled by 100% increased armour, at 20% quality.
	s = New(item.Item{Class: "Helmets", Rarity: "Rare", Armour: 400, Mods: []item.Mod{
		item.ParseMod("+50(48-55) to Armour", item.Mod{Kind: "explicit"}),
		item.ParseMod("100(98-110)% increased Armour", item.Mod{Kind: "explicit"}),
	}})
	s.SetBounds(BoundSuggested)
	r := s.Rows[0]
	if r.Original() != 480 || r.Min != "470" || r.Default(true) != "517" || !r.Enabled {
		t.Fatal("armour must include flat and increased tier bounds", r)
	}
}

func TestWeaponDPS(t *testing.T) {
	for _, tc := range []struct {
		phys, ele float64
		p, e      bool
	}{
		{100, 0, true, false}, {86, 14, true, false}, {85, 15, true, true}, {67, 33, true, true}, {66, 34, false, true},
	} {
		s := New(item.Item{Class: "Bows", Base: "New Bow", Rarity: "Rare", Quality: 20, DPS: 100, PhysicalDPS: tc.phys, ElementalDPS: tc.ele})
		q, err := s.Payload()
		if err != nil || strings.Contains(string(q), `"pdps"`) != tc.p || strings.Contains(string(q), `"edps"`) != tc.e || strings.Contains(string(q), `"dps"`) != (tc.ele > 0) {
			t.Fatal(string(q), err)
		}
	}
	for _, tc := range []struct {
		quality   int
		corrupted bool
		want      float64
	}{
		{0, false, 132}, {10, false, 120}, {25, false, 110}, {10, true, 110},
	} {
		s := New(item.Item{Class: "Bows", Base: "New Bow", Rarity: "Rare", Quality: tc.quality, Corrupted: tc.corrupted, DPS: 110, PhysicalDPS: 110})
		if s.Rows[0].Original() != tc.want {
			t.Fatal(tc, s.Rows[0])
		}
	}
	var offer OfferDetails
	offer.Price.Currency, offer.Price.Amount, offer.Account.Name = "divine", 1, "seller"
	x, ok := offer.OnlineOffer([]byte(`{"extended":{"dps":620,"pdps":401.7,"edps":218.3}}`), "Standard")
	if v, found := x.PhysicalDPS(); !ok || !found || v != 401.7 {
		t.Fatal(x)
	}
	x, ok = offer.OnlineOffer([]byte(`{"extended":{"dps":500}}`), "Standard")
	if _, found := x.PhysicalDPS(); !ok || found {
		t.Fatal(x)
	}
}
