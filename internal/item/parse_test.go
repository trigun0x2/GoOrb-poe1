package item

import (
	_ "embed"
	"math"
	"strings"
	"testing"
)

//go:embed testdata/sword-ru.txt
var swordRU string

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		name, text, base string
		level, gem, tier int
	}{
		{"normal", "Item Class: Helmets\nRarity: Normal\nIron Crown", "Iron Crown", 0, 0, 0},
		{"superior", "Item Class: Helmets\nRarity: Normal\nSuperior Divine Crown", "Divine Crown", 0, 0, 0},
		{"exceptional quality", "Item Class: Body Armours\nRarity: Normal\nSuperior Exceptional Slipstrike Vest", "Slipstrike Vest", 0, 0, 0},
		{"exceptional currency", "Item Class: Stackable Currency\nRarity: Currency\nExceptional Verisium", "Exceptional Verisium", 0, 0, 0},
		{"runeforged", "Item Class: Body Armours\nRarity: Normal\nRuneforged Slipstrike Vest", "Runeforged Slipstrike Vest", 0, 0, 0},
		{"exceptional ru", "Класс предмета: Перчатки\nРедкость: Обычный\nОбразцовые богатые перчатки", "Opulent Gloves", 0, 0, 0},
		{"magic", "Item Class: Rings\nRarity: Magic\nBright Ruby Ring of the Bear", "Ruby Ring", 0, 0, 0},
		{"rare", strings.ReplaceAll(Example, "\n", "\r\n"), "Ruby Ring", 82, 0, 0},
		{"unique", "Item Class: Foci\nRarity: Unique\nThe Eternal Spark\nCrystal Focus\n--------\nItem Level: 80", "Crystal Focus", 80, 0, 0},
		{"currency", "Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 1/10", "Divine Orb", 0, 0, 0},
		{"jewel", "Item Class: Jewels\nRarity: Rare\nMind Star\nSapphire", "Sapphire", 0, 0, 0},
		{"waystone", "Item Class: Waystones\nRarity: Rare\nStar Reach\nWaystone (Tier 13)", "Waystone (Tier 13)", 0, 0, 13},
		{"tablet", "Item Class: Tablet\nRarity: Normal\nDelirium Precursor Tablet", "Delirium Precursor Tablet", 0, 0, 0},
		{"skill", "Rarity: Gem\nMirage Archer\n--------\nLevel: 14\n--------\nRequires: Level 58, 103 Dex", "Mirage Archer", 0, 14, 0},
		{"uncut", "Item Class: Uncut Skill Gems\nRarity: Currency\nUncut Skill Gem (Level 19)", "Uncut Skill Gem", 0, 19, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it, err := Parse(tc.text)
			if err != nil || it.Base != tc.base || it.Level != tc.level || it.GemLevel != tc.gem || it.MapTier != tc.tier {
				t.Fatal(it, err)
			}
		})
	}
}
func TestModifiers(t *testing.T) {
	it, err := Parse(Example + "--------\n+12 to Strength (rune)\n+14 to Dexterity (crafted)\n+18 to Intelligence (desecrated)\n+43 to maximum Life (fractured)\n--------\nCorrupted")
	if err != nil || !it.Corrupted || !it.Fractured || it.Quality != 20 || it.Name != "Ember Loop" || len(it.Mods) != 10 {
		t.Fatal(it, err)
	}
	for i, k := range []string{"implicit", "explicit", "explicit", "explicit", "explicit", "explicit", "rune", "crafted", "desecrated", "fractured"} {
		if it.Mods[i].Kind != k {
			t.Errorf("%d: %+v", i, it.Mods[i])
		}
	}
	m := it.Mods[1]
	if m.Affix != "Prefix" || it.Mods[3].Affix != "Suffix" || m.Tier != 3 || *m.Rolls[0].Range != [2]float64{90, 99} || *m.Value != 94 || m.IDs[0] != "explicit.stat_3299347043" {
		t.Fatal(m)
	}
}

func TestJewelOptionCatalogue(t *testing.T) {
	jewel := Item{Rarity: "Unique", Base: "Diamond"}
	seen := map[string]bool{}
	for line := range strings.Lines(jewelOptions) {
		f := strings.Split(line, "\t")
		mod := jewel.ParseMod(strings.ReplaceAll(f[0], "#", "3")+"(...) — Unscalable Value", Mod{Kind: "explicit"})
		if strings.Join(mod.IDs, ",") != f[3] || !jewel.Variant(mod) {
			t.Fatalf("unreachable option: %s", line)
		}
		if strings.HasSuffix(f[0], " Affinity") {
			seen[f[3]] = true
		}
	}
	if len(seen) < 97 {
		t.Fatalf("only %d distinct affinities", len(seen))
	}
	gear := Item{Rarity: "Unique", Base: "Gold Ring"}
	m := gear.ParseMod("Avatar of Fire", Mod{Kind: "explicit"})
	if len(m.IDs) != 1 || m.IDs[0] != "explicit.stat_346029096" {
		t.Fatalf("jewel option leaked onto equipment: %+v", m)
	}
}
func TestDamage(t *testing.T) {
	for _, test := range []struct {
		text string
		ele  float64
	}{
		{"Elemental Damage: 10-30 (fire), 1-19 (cold)", 60},
		{"Fire Damage: 15-25\nCold Damage: 1-19", 60},
	} {
		it, err := Parse("Item Class: Bows\nRarity: Rare\nSharp Doom\nRider Bow\n--------\nPhysical Damage: 300-1,000 (augmented)\n" + test.text + "\nChaos Damage: 5-15\nAttacks per Second: 2.00\n--------\nSockets: S S\n--------\nAdds 5(1-5) to 25(20-30) Physical Damage")
		if err != nil || it.Sockets != 2 || it.PhysicalDPS != 1300 || math.Abs(it.ElementalDPS-test.ele) > 0.01 || it.DPS != 1380 || *it.Mods[0].Value != 15 {
			t.Fatal(it, err)
		}
	}
}
func TestDefence(t *testing.T) {
	it, err := Parse("Item Class: Body Armours\nRarity: Unique\nThe Guard\nRobe\n--------\nArmour: 1,200\nEvasion Rating: 402\nEnergy Shield: 304")
	if err != nil || it.Armour != 1200 || it.Evasion != 402 || it.Shield != 304 {
		t.Fatal(it, err)
	}
}
func TestInvalid(t *testing.T) {
	for _, s := range []string{"", "secret", "Item Class: Rings", "Rarity: Rare\nBogus", "Класс предмета: Кольца", "Редкость: Редкий\nОшибка", Example + "\x00", strings.Repeat("x", 70000)} {
		if _, err := Parse(s); err == nil {
			t.Error("accepted invalid text")
		}
	}
}
func TestRussianClipboard(t *testing.T) {
	for _, tc := range []struct{ header, base string }{
		{"Класс предмета: Кольца\nРедкость: Волшебный\nСверкающее Кольцо с рубином медведя", "Ruby Ring"},
		{"Класс предмета: Кольца\nRarity: Normal\nRuby Ring", "Ruby Ring"},
		{"Item Class: Rings\nРедкость: Обычный\nКольцо с рубином", "Ruby Ring"},
		{"Редкость: Камень\nОгненный шар", "Fireball"},
		{"Класс предмета: Путевые камни\nРедкость: Обычный\nПутевой камень (Ур. 13)", "Waystone (Tier 13)"},
	} {
		it, err := Parse(tc.header)
		if err != nil || it.Language != Russian || it.Base != tc.base {
			t.Fatal(it, err)
		}
	}
	it, err := Parse("Класс предмета: Двуручные мечи\nРедкость: Обычный\nСвятой длинный меч\n--------\nФизический урон: 1 000-1\u202f200\nАтак в секунду: 1,50\nГнёзда: S S\n--------\n+1\u00a0234 к максимуму здоровья (расколотое)")
	if err != nil || it.PhysicalDPS != 1650 || it.Sockets != 2 || !it.Fractured || len(it.Mods) != 1 || it.Mods[0].Value == nil || *it.Mods[0].Value != 1234 {
		t.Fatal(it, err)
	}
}
func BenchmarkParse(b *testing.B) {
	for _, tc := range []struct {
		name, text, base string
		mods             int
	}{
		{"RingEN", Example, "Ruby Ring", 6},
		{"SwordRU", swordRU, "Holy Longsword", 5},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for range 3000 {
				it, err := Parse(tc.text)
				if err != nil || it.Base != tc.base || len(it.Mods) != tc.mods {
					b.Fatal(it, err)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Parse(tc.text); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
