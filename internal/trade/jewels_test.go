package trade

import (
	"os"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestAmuletAllocations(t *testing.T) {
	const header = "Item Class: Amulets\nRarity: Normal\nDistorted Amulet\n--------\nItem Level: 65\n--------\n"
	const suffix = "\n--------\n{ Implicit Modifier }\n-1 Suffix Modifier allowed"
	ids := []string{"enchant.stat_2954116742|11184", "enchant.stat_2954116742|41811"}
	for _, text := range []string{
		"{ Enhancement }\nAllocates Zarokh's Gift\n{ Enhancement }\nAllocates Shatter Palm",
		"Allocates Zarokh's Gift\nAllocates Shatter Palm",
		"{ Улучшение }\nАктивирует Дар Зарока\n{ Улучшение }\nАктивирует Разбивающая ладонь",
	} {
		it, err := item.Parse(header + text + suffix)
		if err != nil || len(it.Mods) != 3 || it.Mods[2].Kind != "implicit" {
			t.Fatal(it, err)
		}
		s := New(it)
		for i, id := range ids {
			r := &s.Rows[i]
			if r.Kind != "enchant" || !r.Available() || r.Numeric() || !r.Enabled || strings.Join(r.ids, ",") != id {
				t.Fatal(r)
			}
		}
		for _, mask := range []int{3, 1, 2, 0} {
			for i := range ids {
				s.Rows[i].Enabled = mask&(1<<i) != 0
			}
			body, err := s.Payload()
			if err != nil || strings.Contains(string(body), "explicit.stat_2954116742") {
				t.Fatal(string(body), err)
			}
			for i, id := range ids {
				if strings.Contains(string(body), id) != s.Rows[i].Enabled {
					t.Fatal(string(body))
				}
			}
		}
	}
}

func TestPaleSovereign(t *testing.T) {
	raw, err := os.ReadFile("../item/testdata/pale-sovereign.txt")
	if err != nil {
		t.Fatal(err)
	}
	it, err := item.Parse(string(raw))
	if err != nil || len(it.Mods) != 3 || it.Level != 82 {
		t.Fatal(it, err)
	}
	s := New(it)
	body, err := s.Payload()
	if err != nil || !strings.Contains(string(body), `"name":"Pale Sovereign's Demand"`) || !strings.Contains(string(body), `"type":"Diamond"`) {
		t.Fatal(string(body), err)
	}
	for i, id := range []string{"explicit.stat_1867001943|7", "explicit.stat_3850797892|43", "explicit.stat_2541588780|15"} {
		r := s.Rows[i]
		if !r.Enabled || !r.Variant || r.Numeric() || r.Secondary() || !strings.HasSuffix(r.Label, " Affinity") ||
			!strings.Contains(string(body), `"id":"`+id+`","value":{}`) {
			t.Fatal(r, string(body))
		}
	}
	lot := func(middle string) Listing {
		x := Listing{Online: true}
		x.setItem(offerItem{Name: it.Name, BaseType: "Diamond", Rarity: "Unique", ExplicitMods: []modLine{
			{Description: "Grants [Lesser Vitae Affinity]", Hash: "stat.explicit.stat_1867001943"},
			{Description: middle, Hash: "stat_3850797892"},
			{Description: "Grants Greater Assault Affinity", Hash: "explicit.stat_2541588780|15"},
		}})
		return x
	}
	lots := []Listing{lot("Grants Moderate Berserk Affinity"), lot("Grants Moderate Order Affinity")}
	if hits := s.Match(lots); len(hits) != 1 {
		t.Fatal("wrong affinity match", hits)
	}
	s.Rows[1].Enabled = false
	body, err = s.Payload()
	if err != nil || strings.Contains(string(body), "3850797892") || len(s.Match(lots)) != 2 {
		t.Fatal("disabled affinity still applied", string(body), err)
	}
}

func TestUniqueJewelOptions(t *testing.T) {
	for _, tc := range []struct{ name, mod, id string }{
		{"Pale Sovereign's Demand", "Дарует Greater Assault Affinity(...) — Неизменяемое значение", "2541588780|15"},
		{"Megalomaniac", "Allocates Barbaric Strength(...) — Unscalable Value", "2954116742|50562"},
		{"Controlled Metamorphosis", "Only affects Passives in Medium Ring", "3642528642|4"},
		{"From Nothing", "Passives in Radius of Oasis(...) can be Allocated\nwithout being connected to your tree", "2422708892|25100"},
		{"From Nothing", "Пассивные умения в радиусе Оазис могут быть выбраны без связи с остальным деревом", "2422708892|25100"},
		{"Prism of Belief", "+3(1-3) to Level of all Arc(...) Skills", "448592698|98"},
		{"Flesh Crucible", "Oasis(Ancestral Bond-Zealot's Oath)", "3831171903|19"},
	} {
		it, err := item.Parse("Item Class: Jewels\nRarity: Unique\n" + tc.name + "\nDiamond\n--------\n" + tc.mod)
		s := New(it)
		if err != nil || len(s.Rows) != 1 || !s.Rows[0].Enabled || !s.Rows[0].Variant {
			t.Errorf("%s: %+v %v", tc.name, s.Rows, err)
			continue
		}
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), `"id":"explicit.stat_`+tc.id+`"`) {
			t.Errorf("%s: %s %v", tc.name, body, err)
		}
		if tc.name == "Prism of Belief" && s.Rows[0].Min != "3" {
			t.Fatal("missing numeric roll", s.Rows[0])
		}
	}
}
