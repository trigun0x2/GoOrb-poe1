package trade

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

type query struct {
	Name, Type any
	Stats      []struct {
		Type    string
		Filters []struct {
			ID    string
			Value map[string]any
		}
	}
	Filters map[string]struct{ Filters map[string]map[string]any }
}

func payload(t *testing.T, s Search) (q query) {
	t.Helper()
	body, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Query query }
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out.Query
}

func (q query) filter(group, key string) any { return q.Filters[group].Filters[key] }

func (q query) hasStat(id string) bool {
	for _, group := range q.Stats {
		for _, f := range group.Filters {
			if f.ID == id {
				return true
			}
		}
	}
	return false
}

func TestMapSearch(t *testing.T) {
	s := clipboardSample(t, "map")
	q := payload(t, s)
	want := map[string]any{"option": "Map", "discriminator": "map"}
	if !reflect.DeepEqual(q.Type, want) || q.Name != nil {
		t.Fatal(q.Type, q.Name)
	}
	tier := map[string]any{"min": 16.0, "max": 16.0}
	s.SetBounds(BoundSuggested)
	if got := payload(t, s).filter("map_filters", "map_tier"); !reflect.DeepEqual(got, tier) {
		t.Fatal(got)
	}
	for _, key := range []string{"map_blighted", "map_uberblighted"} {
		if got := q.filter("map_filters", key); !reflect.DeepEqual(got, map[string]any{"option": "false"}) {
			t.Fatal(key, got)
		}
	}
	for key, v := range map[string]float64{"map_iiq": 92, "map_iir": 51, "map_packsize": 34, moreScarabs: 60} {
		sampleRoll(t, s, key, v)
	}
	for i := range s.Rows {
		s.Rows[i].Enabled = true
	}
	if !payload(t, s).hasStat(moreScarabs) {
		t.Fatal("scarab bonus is not searchable")
	}

	lots := make([]Listing, 2)
	for i, base := range []string{"Map (Tier 16)", "Map (Tier 15)"} {
		lots[i] = Listing{Online: true}
		lots[i].setItem(offerItem{BaseType: base, Rarity: "Rare"})
	}
	if hits := New(s.Item).Match(lots); len(hits) != 1 || hits[0].base != "Map" {
		t.Fatal(hits)
	}

	it, err := item.Parse("Item Class: Maps\nRarity: Normal\nBlight-ravaged Map (Tier 16)")
	if err != nil {
		t.Fatal(err)
	}
	q = payload(t, New(it))
	if !reflect.DeepEqual(q.Type, want) || !reflect.DeepEqual(q.filter("map_filters", "map_uberblighted"), map[string]any{"option": "true"}) {
		t.Fatal(q)
	}
}

func TestGemSearch(t *testing.T) {
	q := payload(t, clipboardSample(t, "gem-vaal"))
	if q.Type != "Vaal Arc" || q.filter("misc_filters", "gem_level").(map[string]any)["min"] != 20.0 || q.filter("misc_filters", "quality").(map[string]any)["min"] != 20.0 {
		t.Fatal(q)
	}
	it, err := item.Parse("Item Class: Skill Gems\nRarity: Gem\nArc of Surging\n--------\nLevel: 1")
	if err != nil {
		t.Fatal(err)
	}
	if q := payload(t, New(it)); !reflect.DeepEqual(q.Type, map[string]any{"option": "Arc", "discriminator": "alt_x"}) {
		t.Fatal(q.Type)
	}
}

func TestInfluencedArmour(t *testing.T) {
	s := clipboardSample(t, "chest")
	if r := sampleRoll(t, s, "links", 5); r.Enabled {
		t.Fatal("five links selected")
	}
	q := payload(t, s)
	if !reflect.DeepEqual(q.filter("type_filters", "category"), map[string]any{"option": "armour.chest"}) || q.hasStat(influenceID("hunter")) {
		t.Fatal(q)
	}
	for i := range s.Rows {
		s.Rows[i].Enabled = strings.Contains(strings.Join(s.Rows[i].ids, ","), "_influence")
	}
	if q := payload(t, s); !q.hasStat(influenceID("hunter")) || !q.hasStat(influenceID("warlord")) {
		t.Fatal(q)
	}
	lot := Listing{Online: true}
	lot.setItem(offerItem{BaseType: "Astral Plate", Rarity: "Rare", Influences: map[string]bool{"hunter": true, "warlord": true}})
	other := Listing{Online: true}
	other.setItem(offerItem{BaseType: "Astral Plate", Rarity: "Rare", Influences: map[string]bool{"hunter": true}})
	if hits := s.Match([]Listing{lot, other}); len(hits) != 1 {
		t.Fatal(hits)
	}

	base := item.Item{Class: "Body Armours", Base: "Astral Plate", Rarity: "Normal", Level: 100, Influences: []string{"shaper"}}
	s = New(base)
	q = payload(t, s)
	if q.Type != "Astral Plate" || !q.hasStat(influenceID("shaper")) || q.filter("misc_filters", "ilvl").(map[string]any)["min"] != 86.0 ||
		!reflect.DeepEqual(q.filter("misc_filters", "synthesised_item"), map[string]any{"option": "false"}) {
		t.Fatal(q)
	}
}

func TestLinks(t *testing.T) {
	it := item.Item{Class: "Body Armours", Base: "Astral Plate", Name: "Kaom's Heart", Rarity: "Unique", Sockets: 6, Links: 6}
	s := New(it)
	if q := payload(t, s); q.filter("socket_filters", "links").(map[string]any)["min"] != 6.0 {
		t.Fatal(q)
	}
	lots := make([]Listing, 2)
	for i, groups := range [][]int{{0, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 1}} {
		raw := offerItem{Name: it.Name, BaseType: it.Base, Rarity: "Unique"}
		for _, g := range groups {
			raw.Sockets = append(raw.Sockets, struct{ Group int }{g})
		}
		lots[i] = Listing{Online: true}
		lots[i].setItem(raw)
	}
	if hits := s.Match(lots); len(hits) != 1 || *hits[0].values["links"] != 6 {
		t.Fatal(hits)
	}
}

func TestLinksOption(t *testing.T) {
	for _, tc := range []struct {
		class         string
		links, limit  float64
		sockets       int
		secondary, on bool
	}{
		{"Body Armours", 1, 6, 1, false, false},
		{"Body Armours", 4, 6, 6, false, false},
		{"Body Armours", 6, 6, 6, false, true},
		{"Bows", 3, 6, 5, false, false},
		{"Helmets", 4, 4, 4, true, false},
		{"Wands", 2, 3, 3, true, false},
	} {
		s := New(item.Item{Class: tc.class, Base: "Base", Name: "Name", Rarity: "Rare", Sockets: tc.sockets, Links: int(tc.links)})
		i := slices.IndexFunc(s.Rows, func(r Row) bool { return r.key == "links" })
		if i < 0 {
			t.Fatal("no links filter", tc)
		}
		r := &s.Rows[i]
		if low, high, ok := r.Limits(); !ok || low != 1 || high != tc.limit || r.Secondary() != tc.secondary || r.Enabled != tc.on || r.Original() != tc.links {
			t.Fatal(tc, *r)
		}
		s.SetBounds(BoundSuggested)
		if r.Min != format(tc.links) || r.Max != "" {
			t.Fatal("tolerance applied to links", *r)
		}
		r.Enabled, r.Min = true, format(tc.limit)
		if q := payload(t, s); q.filter("socket_filters", "links").(map[string]any)["min"] != tc.limit {
			t.Fatal(q)
		}
	}
	for _, r := range New(item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Rare"}).Rows {
		if r.key == "links" {
			t.Fatal("links on an item without sockets")
		}
	}
}

func TestClusterSearch(t *testing.T) {
	s := clipboardSample(t, "cluster")
	s.SetBounds(BoundSuggested)
	q := payload(t, s)
	if q.Type != "Large Cluster Jewel" {
		t.Fatal(q.Type)
	}
	for _, id := range []string{"enchant.stat_3086156145", "enchant.stat_3948993189|13", "explicit.stat_1153801980"} {
		if !q.hasStat(id) {
			t.Error("missing", id)
		}
	}
	if q.hasStat("explicit.stat_3258414199") {
		t.Error("minor bonus selected")
	}
}

func TestUniqueState(t *testing.T) {
	q := payload(t, clipboardSample(t, "mageblood"))
	if q.Name != "Mageblood" || q.Type != "Heavy Belt" || q.filter("misc_filters", "foulborn_item").(map[string]any) != nil {
		t.Fatal(q)
	}
	q = payload(t, New(item.Item{Class: "Belts", Base: "Heavy Belt", Name: "Mageblood", Rarity: "Unique", Foulborn: true, Unidentified: true}))
	yes, no := map[string]any{"option": "true"}, map[string]any{"option": "false"}
	if !reflect.DeepEqual(q.filter("misc_filters", "foulborn_item"), yes) || !reflect.DeepEqual(q.filter("misc_filters", "identified"), no) {
		t.Fatal(q)
	}
}

func TestLocalWeaponModifiersInDPS(t *testing.T) {
	s := clipboardSample(t, "sword-ru")
	hidden := 0
	for _, r := range s.Rows {
		if r.HiddenBy == IncludedInDPS {
			hidden++
		}
	}
	if hidden != 3 || !sampleRoll(t, s, "pdps", 257.61).Enabled {
		t.Fatal(hidden, s.Rows)
	}
}

func TestPropertyTypes(t *testing.T) {
	var offer OfferDetails
	offer.Price.Amount, offer.Price.Currency, offer.Account.Name = 1, "chaos", "Fixture"
	x, ok := offer.OnlineOffer([]byte(`{"baseType":"Lion Sword","rarity":"Rare","sockets":[{"group":0},{"group":0},{"group":1}],
		"influences":{"shaper":true},"properties":[{"name":"Крит","type":12,"values":[["5.50%",0]]},{"name":"Скорость","type":13,"values":[["1.45",1]]}],
		"explicitMods":["Trigger a Socketed Spell when you Use a Skill, with a 8 second Cooldown\nSpells Triggered this way have 150% more Cost"]}`), "Standard")
	if !ok || *x.values["crit"] != 5.5 || *x.values["aps"] != 1.45 || *x.values["sockets"] != 3 || *x.values["links"] != 2 {
		t.Fatal(x)
	}
	if _, ok := x.values["explicit.stat_3079007202"]; !ok {
		t.Fatal("multi-line modifier lost", x.values)
	}
}

func TestViscera(t *testing.T) {
	s := clipboardSample(t, "viscera")
	raw, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"query":{"filters":{"type_filters":{"filters":{"category":{"option":"viscera.leg"}}}},` +
		`"stats":[{"filters":[{"id":"implicit.stat_1590183647","value":{"min":-48}},{"id":"implicit.stat_3971521684","value":{"min":20}}],"type":"and"}],` +
		`"status":{"option":"online"}},"sort":{"price":"asc"}}`
	if string(raw) != want {
		t.Fatal(string(raw))
	}
	if s.CanFilterBase() || s.CanFilterRarity() || s.SameBase {
		t.Fatal("unsupported filters offered")
	}
}
