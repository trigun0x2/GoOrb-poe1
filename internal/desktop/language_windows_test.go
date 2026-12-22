package desktop

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func swordRU(t testing.TB) string {
	t.Helper()
	data, err := os.ReadFile("../item/testdata/sword-ru.txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBrowserTradeLink(t *testing.T) {
	s := trade.New(item.Item{Language: item.Russian, Base: "Ruby Ring", Rarity: "Rare", Class: "Rings"})
	link, err := s.URL("HC Season")
	if err != nil {
		t.Fatal(err)
	}
	ru := browserTradeLink(link, item.Russian)
	if !strings.HasPrefix(ru, "https://ru.pathofexile.com/trade2/search/poe2/HC%20Season?q=") ||
		strings.Replace(ru, "://ru.", "://www.", 1) != link || browserTradeLink(link, item.English) != link {
		t.Fatal(ru, link)
	}
}

func TestRussianSword(t *testing.T) {
	it, err := item.Parse(strings.ReplaceAll(swordRU(t), "\n", "\r\n"))
	if err != nil || it.Language != item.Russian || it.Base != "Holy Longsword" || it.Name != "Скорбящий голод" || it.DisplayBase != "Святой длинный меч" || it.Class != "Two Hand Swords" || it.Rarity != "Rare" || it.Level != 79 || math.Abs(it.DPS-214.675) > 1e-8 || len(it.Mods) != 5 {
		t.Fatal(it, err)
	}
	s := trade.New(it)
	for i, tc := range []struct {
		id, kind, affix string
		tier            int
		value           float64
	}{
		{"implicit.stat_824444452", "implicit", "", 0, 100},
		{"explicit.stat_1940865751", "explicit", "Prefix", 3, 33.5},
		{"desecrated.stat_2879725899", "desecrated", "Prefix", 1, 96},
		{"explicit.stat_821021828", "explicit", "Suffix", 3, 3},
		{"crafted.stat_210067635", "crafted", "Suffix", 2, 24},
	} {
		m := it.Mods[i]
		if len(m.IDs) != 1 || m.IDs[0] != tc.id || m.Kind != tc.kind || m.Tier != tc.tier || m.Affix != tc.affix || m.Value == nil || *m.Value != tc.value {
			t.Errorf("%d: %+v", i, m)
		}
	}
	if *it.Mods[1].Rolls[0].Range != [2]float64{21, 32} || *it.Mods[1].Rolls[1].Range != [2]float64{36, 54} {
		t.Fatal(it.Mods[1])
	}
	initial, err := s.Payload()
	if err != nil || !strings.Contains(string(initial), `"category":{"option":"weapon.twosword"}`) || !strings.Contains(string(initial), `"pdps":{"min":257.61}`) || strings.Contains(string(initial), "Holy Longsword") || strings.Contains(string(initial), "ilvl") {
		t.Fatal(string(initial), err)
	}
	s.SameBase = true
	for i := range s.Rows {
		s.Rows[i].Enabled = true
	}
	data, err := s.Payload()
	if err != nil || !strings.Contains(string(data), `"type":"Holy Longsword"`) || strings.Contains(string(data), "Скорбящий") || !strings.Contains(string(data), "crafted.stat_210067635") || !strings.Contains(string(data), "desecrated.stat_2879725899") {
		t.Fatal(string(data), err)
	}
	t.Logf("DPS %.3f, %d mods, %s", it.DPS, len(it.Mods), data)
}

func TestMixedClient(t *testing.T) {
	for _, tc := range []struct{ body, base, name string }{
		{"Амулеты\nРедкость: Уникальный\nАстраментис\nЗвёздный амулет", "Stellar Amulet", "Astramentis"},
		{"Амулеты\nРедкость: Уникальный\nAstramentis\nЗвездный амулет", "Stellar Amulet", "Astramentis"},
		{"Амулеты\nРедкость: Уникальный\nАстраментис\nStellar Amulet", "Stellar Amulet", "Astramentis"},
		{"Амулеты\nРедкость: Уникальный\nNew Untranslated\nNew Amulet", "New Amulet", "New Untranslated"},
	} {
		it, e := item.Parse("Класс предмета: " + tc.body)
		q := market.Lookup("Season", it)
		if e != nil || it.Language != item.Russian || q.Name != tc.name || q.Base != tc.base || q.Category != "accessory" {
			t.Fatal(it, q, e)
		}
	}
	for _, tc := range []struct{ raw, want string }{
		{"Божественная сфера", "Divine Orb"}, {"Divine Orb", "Divine Orb"}, {"Чародейский расплав (Уровень 19)", "Thaumaturgic Flux (Level 19)"}, {"Thaumaturgic Flux (Level 19)", "Thaumaturgic Flux (Level 19)"}, {"Неогранённый камень умения (уровень 19)", "Uncut Skill Gem (Level 19)"},
	} {
		it, err := item.Parse("Класс предмета: Валюта\nРедкость: Валюта\n" + tc.raw)
		if err != nil || market.ExchangeItem(it) != tc.want || it.Language != item.Russian {
			t.Fatal(it, market.ExchangeItem(it), err)
		}
	}
	ru, err := item.Parse("Класс предмета: Кольца\nРедкость: Редкий\nЛедяное око\nRuby Ring\n--------\n+95 к максимуму здоровья\n+32% to Fire Resistance\n--------\nОсквернено")
	if err != nil || len(ru.Mods) != 2 || !ru.Corrupted {
		t.Fatal(ru, err)
	}
	en, _ := item.Parse("Item Class: Rings\nRarity: Rare\nName\nRuby Ring\n--------\n+95 to maximum Life\n+32% to Fire Resistance\n--------\nCorrupted")
	for _, it := range []item.Item{ru, en} {
		s := trade.New(it)
		var covered, active, secondary int
		for _, r := range s.Rows {
			switch {
			case r.HiddenBy == trade.IncludedInTotal && !r.Enabled:
				covered++
			case r.Kind == "pseudo" && r.Enabled:
				active++
			case r.Kind == "pseudo" && r.Secondary():
				secondary++
			}
		}
		if covered != 2 || active != 2 || secondary != 1 {
			t.Fatal(s.Rows)
		}
	}
	a, errRU := trade.New(ru).Payload()
	b, errEN := trade.New(en).Payload()
	if errRU != nil || errEN != nil || string(a) != string(b) {
		t.Fatal(string(a), string(b), errRU, errEN)
	}
}

func TestUnknownRussianName(t *testing.T) {
	for _, header := range []string{"Новый амулет\nStellar Amulet", "Astramentis\nНеизвестная база"} {
		it, err := item.Parse("Класс предмета: Амулеты\nРедкость: Уникальный\n" + header)
		if err != nil || it.Language != item.Russian || market.Lookup("Standard", it) != (market.Query{}) {
			t.Fatal(it, err)
		}
		if _, err := trade.New(it).Payload(); err == nil {
			t.Fatal("sent unknown localized name")
		}
	}
}

func TestClientPreference(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "client.json")
	a := application{configDir: dir}
	for _, lang := range []item.Language{item.Russian, item.English} {
		a.rememberLanguage(lang)
		if loadLanguage(path) != lang {
			t.Fatal("not saved", lang)
		}
	}
	a.demo = true
	a.rememberLanguage(item.Russian)
	if loadLanguage(path) != item.English {
		t.Fatal("demo changed preference")
	}
	if err := os.WriteFile(path, []byte(`{"language":"xx"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if loadLanguage(path) != "" {
		t.Fatal("bad language accepted")
	}
}

func TestInterfaceFollowsClient(t *testing.T) {
	a := application{offerClient: market.New()}
	if a.language() != item.English || a.listingStatus().title != "Hover here to search" {
		t.Fatal("missing English default")
	}
	a.clientLanguage = item.Russian
	if a.listingStatus().badge != "Готов к поиску" {
		t.Fatal("saved client ignored")
	}
	for _, tc := range []struct{ header, ready, loading, invalid string }{
		{"Item Class: Rings\nRarity: Normal\nRuby Ring", "Ready", "Loading", "Invalid number"},
		{"Класс предмета: Кольца\nРедкость: Обычный\nRuby Ring", "Готов к поиску", "Загрузка", "Некорректное число"},
	} {
		it, err := item.Parse(tc.header + "\n--------\n+95 to maximum Life")
		if err != nil {
			t.Fatal(err)
		}
		a.ui.search = trade.New(it)
		if a.listingStatus().badge != tc.ready {
			t.Fatal(a.listingStatus())
		}
		a.cancelOffers = func() {}
		a.prices.request = market.OfferRequest{Endpoint: market.RateFetch, Started: time.Now(), Count: 10, Host: "trade.example"}
		if !strings.HasPrefix(a.listingStatus().badge, tc.loading) {
			t.Fatal(a.listingStatus())
		}
		a.cancelOffers = nil
		a.ui.search.Rows[0].Enabled = true
		a.ui.search.Rows[0].Min = "bad"
		if _, err := a.ui.search.Payload(); err == nil || !strings.HasPrefix(err.Error(), tc.invalid) {
			t.Fatal(err)
		}
		a.clientLanguage = it.Language
	}
}
