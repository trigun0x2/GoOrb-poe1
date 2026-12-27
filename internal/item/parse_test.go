package item

import (
	_ "embed"
	"math"
	"slices"
	"strings"
	"testing"
)

//go:embed testdata/sword-ru.txt
var swordRU string

//go:embed testdata/chest.txt
var chestEN string

//go:embed testdata/viscera.txt
var visceraEN string

//go:embed testdata/map.txt
var mapEN string

//go:embed testdata/gem-vaal.txt
var vaalEN string

//go:embed testdata/cluster.txt
var clusterEN string

//go:embed testdata/flask.txt
var flaskEN string

func parse(t *testing.T, text string) Item {
	t.Helper()
	it, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func checkMods(t *testing.T, it Item, want []string) {
	t.Helper()
	if len(it.Mods) != len(want) {
		t.Fatalf("got %d modifiers, want %d: %+v", len(it.Mods), len(want), it.Mods)
	}
	for i, id := range want {
		if strings.Join(it.Mods[i].IDs, ",") != id {
			t.Errorf("%q: %v, want %s", it.Mods[i].Text, it.Mods[i].IDs, id)
		}
	}
}

func TestInfluencedChest(t *testing.T) {
	it := parse(t, strings.ReplaceAll(chestEN, "\n", "\r\n"))
	if it.Sockets != 6 || it.Links != 5 || it.Armour != 1254 || it.Quality != 20 || it.Prefixes != 2 || it.Suffixes != 3 ||
		!it.Corrupted || !it.Fractured || !slices.Equal(it.Influences, []string{"hunter", "warlord"}) {
		t.Fatalf("%+v", it)
	}
	checkMods(t, it, []string{
		"enchant.stat_2677401098", "", // Alternate quality is not a trade stat.
		"implicit.stat_1880071428", "implicit.stat_2901986750",
		"fractured.stat_3299347043", "explicit.stat_983749596", "explicit.stat_3372524247", "explicit.stat_734614379", "crafted.stat_4220027924",
	})
	if m := it.Mods[4]; m.AffixName != "Runebinder's" || m.Affix != "Prefix" || m.Tier != 1 || *m.Rolls[0].Range != [2]float64{115, 129} {
		t.Fatal(m)
	}
	if m := it.Mods[8]; m.Rank != 3 || m.Affix != "Suffix" {
		t.Fatal(m)
	}
}

func TestMap(t *testing.T) {
	it := parse(t, mapEN)
	name, discriminator := it.TradeType()
	if it.Base != "Map" || it.MapTier != 16 || it.Quality != 20 || name != "Map" || discriminator != "map" ||
		!slices.Equal(it.Map, []MapProperty{{"Item Quantity", 92}, {"Item Rarity", 51}, {"Monster Pack Size", 34}, {"More Scarabs", 60}}) {
		t.Fatalf("%+v", it)
	}
	checkMods(t, it, []string{"explicit.stat_3448216135", "explicit.stat_4181072906"})
	it = parse(t, "Класс предмета: Карты\nРедкость: Обычный\nКарта (Ур. 14)\n--------\nКоличество предметов: +12%")
	if it.Base != "Map" || it.MapTier != 14 || len(it.Map) != 1 || it.Map[0] != (MapProperty{"Item Quantity", 12}) {
		t.Fatalf("%+v", it)
	}
}

func TestGems(t *testing.T) {
	it := parse(t, vaalEN)
	if it.Base != "Vaal Arc" || it.GemLevel != 20 || it.Quality != 20 || !it.Corrupted || len(it.Mods) != 0 {
		t.Fatalf("%+v", it)
	}
	if name, d := it.TradeType(); name != "Vaal Arc" || d != "" {
		t.Fatal(name, d)
	}
	it = parse(t, strings.Replace(vaalEN, "Gem\nArc", "Gem\nArc of Surging", 1))
	if name, d := it.TradeType(); name != "Vaal Arc" || d != "alt_x" {
		t.Fatal(name, d)
	}
	it = parse(t, "Item Class: Skill Gems\nRarity: Gem\nArc of Surging\n--------\nLevel: 1\n--------\nRequirements:\nLevel: 12")
	if name, d := it.TradeType(); it.Base != "Arc of Surging" || it.GemLevel != 1 || name != "Arc" || d != "alt_x" {
		t.Fatal(it, name, d)
	}
}

func TestClusterAndFlask(t *testing.T) {
	it := parse(t, clusterEN)
	if it.Base != "Large Cluster Jewel" || it.Level != 84 {
		t.Fatalf("%+v", it)
	}
	checkMods(t, it, []string{"enchant.stat_3086156145", "enchant.stat_4079888060", "enchant.stat_3948993189|13", "explicit.stat_1153801980", "explicit.stat_3258414199"})
	it = parse(t, flaskEN)
	if it.Base != "Granite Flask" || it.Quality != 20 {
		t.Fatalf("%+v", it)
	}
	checkMods(t, it, []string{"explicit.stat_388617051", "explicit.stat_1693613464"})
}

func TestNamePrefixes(t *testing.T) {
	it := parse(t, "Item Class: Belts\nRarity: Unique\nFoulborn Mageblood\nHeavy Belt")
	if it.Name != "Mageblood" || !it.Foulborn || it.DisplayName != "Foulborn Mageblood" {
		t.Fatalf("%+v", it)
	}
	it = parse(t, "Item Class: Rings\nRarity: Rare\nEmber Loop\nSynthesised Ruby Ring\n--------\nSynthesised Item\n--------\nSplit")
	if it.Base != "Ruby Ring" || !it.Synthesised || !it.Split || len(it.Mods) != 0 {
		t.Fatalf("%+v", it)
	}
	it = parse(t, "Item Class: Divination Cards\nRarity: Divination Card\nThe Doctor\n--------\nStack Size: 1/8\n--------\nHeadhunter\nCorrupted")
	if it.Base != "The Doctor" || len(it.Mods) != 0 {
		t.Fatalf("%+v", it)
	}
}

func TestWrappedModifier(t *testing.T) {
	const full = "Trigger a Socketed Spell when you Use a Skill, with a 8 second Cooldown\nSpells Triggered this way have 150% more Cost"
	const header = "Item Class: Wands\nRarity: Rare\nTest\nImbued Wand\n--------\nItem Level: 80\n--------\n"
	for _, text := range []string{
		"{ Master Crafted Suffix Modifier \"of Crafting\" }\n" + full,
		"+10 to Strength\n" + strings.ReplaceAll(full, "\n", " (crafted)\n") + " (crafted)",
	} {
		it := parse(t, header+text)
		m := it.Mods[len(it.Mods)-1]
		if len(m.IDs) != 1 || m.IDs[0] != "crafted.stat_3079007202" || len(it.Mods) != 1+strings.Count(text, "Strength") {
			t.Fatalf("%+v", it.Mods)
		}
	}
}

func TestLocalModifiers(t *testing.T) {
	for _, tc := range []struct{ class, base, text, id string }{
		{"Two Hand Swords", "Lion Sword", "10% increased Attack Speed", "explicit.stat_210067635"},
		{"Rings", "Ruby Ring", "10% increased Attack Speed", "explicit.stat_681332047"},
		{"One Hand Swords", "Unknown New Sword", "10% increased Attack Speed", "explicit.stat_210067635"},
		{"Body Armours", "Astral Plate", "+100 to Armour", "explicit.stat_3484657501"},
		{"Rings", "Ruby Ring", "+100 to Armour", "explicit.stat_809229260"},
	} {
		it := Item{Class: tc.class, Base: tc.base}
		if m := it.ParseMod(tc.text, Mod{Kind: "explicit"}); len(m.IDs) != 1 || m.IDs[0] != tc.id {
			t.Errorf("%s %s: %v", tc.base, tc.text, m.IDs)
		}
	}
}

func TestUnusableEquipmentHeader(t *testing.T) {
	const claw = "Item Class: Claws\nRarity: Rare\n" + unusableEN + "\n--------\nFoe Core\nImperial Claw\n--------\nQuality: +20% (augmented)\n" +
		"Physical Damage: 22-128 (augmented)\nAttacks per Second: 1.50\n--------\nSockets: G-G-B \n--------\nItem Level: 83"
	it, err := Parse(strings.ReplaceAll(claw, "\n", "\r\n"))
	if err != nil || it.Name != "Foe Core" || it.Base != "Imperial Claw" || it.Level != 83 || it.Links != 3 || it.DPS != 112.5 {
		t.Fatal(it, err)
	}
	ru, err := Parse(strings.Replace(swordRU, "Скорбящий голод", unusableRU+"\n--------\nСкорбящий голод", 1))
	if err != nil || ru.DisplayName != "Скорбящий голод" || ru.DisplayBase != "Меч льва" || ru.Level != 79 {
		t.Fatal(ru, err)
	}
	if _, err := Parse("Item Class: Claws\nRarity: Rare\n" + unusableEN + "\n--------\nItem Level: 83"); err == nil {
		t.Fatal("accepted item level as a base")
	}
}

func TestRussianClipboard(t *testing.T) {
	it := parse(t, swordRU)
	if it.Language != Russian || it.Base != "Lion Sword" || it.Class != "Two Hand Swords" || it.Level != 79 || it.Sockets != 6 || it.Links != 4 ||
		it.CritChance != 5 || it.AttacksPerSecond != 1.55 || it.Prefixes != 2 || it.Suffixes != 1 {
		t.Fatalf("%+v", it)
	}
	checkMods(t, it, []string{"explicit.stat_1940865751", "explicit.stat_1509134228", "crafted.stat_210067635"})
	for _, header := range []string{
		"Класс предмета: Кольца\nРедкость: Обычный\nКольцо с рубином",
		"Класс предмета: Кольца\nRarity: Normal\nRuby Ring",
		"Item Class: Rings\nРедкость: Обычный\nКольцо с рубином",
	} {
		if it := parse(t, header); it.Language != Russian || it.Base != "Ruby Ring" {
			t.Fatal(it)
		}
	}
}

func TestModifiers(t *testing.T) {
	it := parse(t, Example+"\n--------\n+12 to Strength (enchant)\n+14 to Dexterity (crafted)\n+43 to maximum Life (fractured)\n--------\nCorrupted")
	if !it.Corrupted || !it.Fractured || it.Quality != 20 || it.Name != "Ember Loop" || len(it.Mods) != 9 {
		t.Fatal(it)
	}
	for i, k := range []string{"implicit", "explicit", "explicit", "explicit", "explicit", "explicit", "enchant", "crafted", "fractured"} {
		if it.Mods[i].Kind != k {
			t.Errorf("%d: %+v", i, it.Mods[i])
		}
	}
	m := it.Mods[1]
	if m.Affix != "Prefix" || it.Mods[3].Affix != "Suffix" || m.Tier != 3 || *m.Rolls[0].Range != [2]float64{90, 99} || *m.Value != 94 || m.IDs[0] != "explicit.stat_3299347043" {
		t.Fatal(m)
	}
}

func TestUnmappedModifiers(t *testing.T) {
	const header = "Item Class: Rings\nRarity: Unique\nTest\nGold Ring\n--------\n"
	it, err := Parse(header + "Limited to: 1\n--------\nRequirements:\nLevel: 48\n--------\nItem Level: 80\n--------\n" +
		"{ Implicit Modifier }\nUncatalogued: immune to fog\n--------\n" +
		"{ Unique Modifier }\nUncatalogued effect without a number\n" +
		"{ Suffix Modifier \"of Ulaman\" (Tier: 1) }\n7(7-9)% increased Uncatalogued Value\n" +
		"--------\nThe forgotten city\nwas never the same.\n--------\nNote: ~b/o 5 divine")
	if err != nil || len(it.Mods) != 3 || it.Level != 80 {
		t.Fatal(it, err)
	}
	for _, m := range it.Mods {
		if len(m.IDs) != 0 || m.Text == "" {
			t.Fatal(m)
		}
	}
	if it.Mods[0].Kind != "implicit" || it.Mods[1].Text != "Uncatalogued effect without a number" {
		t.Fatal(it.Mods)
	}
	m := it.Mods[2]
	if m.Affix != "Suffix" || m.Tier != 1 || m.Text != "7% increased Uncatalogued Value" || len(m.Rolls) != 1 || m.Rolls[0].Range == nil || *m.Rolls[0].Range != [2]float64{7, 9} {
		t.Fatal(m)
	}

	it, err = Parse(header + "Uncatalogued effect\n+94 to maximum Life")
	if err != nil || len(it.Mods) != 2 || len(it.Mods[1].IDs) != 1 {
		t.Fatal(it, err)
	}
	it, err = Parse("Класс предмета: Кольца\nРедкость: Уникальный\nТест\nЗолотое кольцо\n--------\n{ Уникальное свойство }\nНовый эффект: действует постоянно\n--------\nПримечание: ~b/o 2 divine")
	if err != nil || len(it.Mods) != 1 || it.Mods[0].Text != "Новый эффект: действует постоянно" {
		t.Fatal(it, err)
	}
}

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		name, text, base string
		level, gem, tier int
	}{
		{"normal", "Item Class: Helmets\nRarity: Normal\nIron Crown", "Iron Crown", 0, 0, 0},
		{"superior", "Item Class: Helmets\nRarity: Normal\nSuperior Hubris Circlet", "Hubris Circlet", 0, 0, 0},
		{"magic", "Item Class: Rings\nRarity: Magic\nBright Ruby Ring of the Bear", "Ruby Ring", 0, 0, 0},
		{"rare", strings.ReplaceAll(Example, "\n", "\r\n"), "Ruby Ring", 82, 0, 0},
		{"unique", "Item Class: Shields\nRarity: Unique\nPrism Guardian\nArchon Kite Shield\n--------\nItem Level: 80", "Archon Kite Shield", 80, 0, 0},
		{"currency", "Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 1/10", "Divine Orb", 0, 0, 0},
		{"jewel", "Item Class: Jewels\nRarity: Rare\nMind Star\nCobalt Jewel", "Cobalt Jewel", 0, 0, 0},
		{"magic map", "Item Class: Maps\nRarity: Magic\nChilling Map (Tier 5) of Smothering", "Map", 0, 0, 5},
		{"blighted map", "Item Class: Maps\nRarity: Normal\nBlighted Map (Tier 13)", "Blighted Map", 0, 0, 13},
		{"skill", "Rarity: Gem\nFireball\n--------\nLevel: 14\n--------\nRequirements:\nLevel: 58", "Fireball", 0, 14, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it, err := Parse(tc.text)
			if err != nil || it.Base != tc.base || it.Level != tc.level || it.GemLevel != tc.gem || it.MapTier != tc.tier {
				t.Fatal(it, err)
			}
		})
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
		it, err := Parse("Item Class: Bows\nRarity: Rare\nSharp Doom\nThicket Bow\n--------\nPhysical Damage: 300-1,000 (augmented)\n" + test.text + "\nChaos Damage: 5-15\nAttacks per Second: 2.00\n--------\nSockets: G G\n--------\nAdds 5(1-5) to 25(20-30) Physical Damage")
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

func BenchmarkParse(b *testing.B) {
	for _, tc := range []struct {
		name, text, base string
		mods             int
	}{
		{"RingEN", Example, "Ruby Ring", 6},
		{"SwordRU", swordRU, "Lion Sword", 3},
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

func TestViscera(t *testing.T) {
	raw := visceraEN
	it, err := Parse(raw)
	if err != nil || it.Class != "Viscera" || it.Base != "Greater Scholar's Leg" || it.DisplayBase != it.Base || it.BodyPart != "leg" || it.Level != 83 || it.Rarity != "" || len(it.Mods) != 2 {
		t.Fatalf("%+v %v", it, err)
	}
	boots, gloves := it.Mods[0], it.Mods[1]
	if boots.Kind != "implicit" || !slices.Equal(boots.IDs, []string{"implicit.stat_1590183647"}) || !boots.Invert || boots.Better != -1 || *boots.Value != 48 ||
		!slices.Equal(gloves.IDs, []string{"implicit.stat_3971521684"}) || gloves.Invert || *gloves.Value != 20 {
		t.Fatalf("%+v %+v", boots, gloves)
	}
	for text, part := range map[string]string{"Head": "head", "Torso": "body", "Upper Limb": "arm", "Нижняя конечность": "leg"} {
		if it, err := Parse(strings.Replace(raw, "Lower Limb", text, 1)); err != nil || it.BodyPart != part {
			t.Fatal(text, it.BodyPart, err)
		}
	}
	for _, text := range []string{strings.Replace(raw, "Lower Limb", "Tail", 1), "Item Class: Viscera\nHead", "Item Class: Viscera\n--------\nHead"} {
		if _, err := Parse(text); err == nil {
			t.Fatal("accepted an unknown item", text)
		}
	}
}
