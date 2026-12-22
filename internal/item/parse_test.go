package item

import (
	_ "embed"
	"math"
	"strings"
	"testing"
)

//go:embed testdata/sword-ru.txt
var swordRU string

func TestGrantedSkillTemplates(t *testing.T) {
	for line := range strings.Lines(skillTemplates) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		mod := ParseMod(strings.Replace(f[0], "#", "19", 1), Mod{Kind: "explicit"})
		if mod.Kind != "skill" || mod.Value == nil || *mod.Value != 19 || strings.Join(mod.IDs, ",") != f[3] {
			t.Errorf("unresolved skill %s", f[0])
		}
	}
}

func TestRussianWaystoneProperties(t *testing.T) {
	it, err := Parse("Класс предмета: Путевые камни\nРедкость: Обычный\nПутевой камень (Ур. 13)\n--------\nУровень монстров: 77\nДоступно возрождений: 0\nРазмер групп: +12%\nРедкость предметов: +20%")
	if err != nil || len(it.Waystone) != 4 || it.Waystone[1].Value != 0 || it.Waystone[2].Name != "Pack Size" || it.Waystone[2].Value != 12 {
		t.Fatal(err, it)
	}
}

func TestUnusableEquipmentHeader(t *testing.T) {
	const crossbow = `Item Class: Crossbows
Rarity: Rare
You cannot use this item. Its stats will be ignored
--------
Foe Core
Infernal Crossbow
--------
Quality: +20% (augmented)
Physical Damage: 22-127 (augmented)
Fire Damage: 266-442 (fire)
Attacks per Second: 1.50
--------
Sockets: S S
--------
Item Level: 83
--------
{ Implicit Modifier }
20% more Ignite duration`
	it, err := Parse(strings.ReplaceAll(crossbow, "\n", "\r\n"))
	if err != nil || it.Name != "Foe Core" || it.DisplayName != it.Name || it.Base != "Infernal Crossbow" || it.DisplayBase != it.Base ||
		it.Class != "Crossbows" || it.Level != 83 || it.Sockets != 2 || it.DPS != 642.75 || len(it.Mods) != 1 {
		t.Fatal(it, err)
	}
	ru, err := Parse(strings.Replace(swordRU, "Скорбящий голод", unusableRU+"\n--------\nСкорбящий голод", 1))
	if err != nil || ru.DisplayName != "Скорбящий голод" || ru.DisplayBase != "Святой длинный меч" || ru.Level != 79 {
		t.Fatal(ru, err)
	}
	if _, err := Parse("Item Class: Crossbows\nRarity: Rare\n" + unusableEN); err == nil {
		t.Fatal("accepted a warning without an item")
	}
	if _, err := Parse("Item Class: Crossbows\nRarity: Rare\n" + unusableEN + "\n--------\nItem Level: 83\n--------\nSockets: S S"); err == nil {
		t.Fatal("accepted item level as a base")
	}
}

func TestRussianModifierMarkup(t *testing.T) {
	for _, tc := range []struct {
		text, kind, id string
		value          float64
	}{
		{"-12} к порогу оглушения за каждые 10 максимума рунического барьера", "rune", "rune.stat_2838678452", -12},
		{"Каждая единица свирепости[Rage|] также дарует 3(1-5)% увеличение получаемого физического урона", "explicit", "explicit.stat_70236565", 3},
		{"Каждая единица свирепостиRage| также дарует 4% увеличение получаемого физического урона", "explicit", "explicit.stat_70236565", 4},
	} {
		m := ParseMod(tc.text, Mod{Kind: tc.kind})
		if m.Raw != tc.text || strings.ContainsAny(m.Text, "|}") || len(m.IDs) != 1 || m.IDs[0] != tc.id || len(m.Rolls) != 1 || m.Value == nil || *m.Value != tc.value || m.Invert {
			t.Fatal(m)
		}
	}
}

func TestUnmappedModifiers(t *testing.T) {
	const header = "Item Class: Rings\nRarity: Unique\nTest\nGold Ring\n--------\n"
	it, err := Parse(header + "Limited to: 1\n--------\nRequires: Level 48\n--------\nItem Level: 80\n--------\n" +
		"{ Implicit Modifier }\nUncatalogued: immune to fog\n--------\n" +
		"{ Unique Modifier }\nUncatalogued effect without a number\n" +
		"{ Suffix Modifier \"of Ulaman\" (Tier: 1) }\n7(7-9)% increased Strength and Dexterity\n" +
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
	if m.Affix != "Suffix" || m.Tier != 1 || m.Text != "7% increased Strength and Dexterity" || len(m.Rolls) != 1 || m.Rolls[0].Range == nil || *m.Rolls[0].Range != [2]float64{7, 9} {
		t.Fatal(m)
	}

	it, err = Parse(header + "Uncatalogued effect\n+94 to maximum Life\n--------\nBonded: New effect (rune)")
	if err != nil || len(it.Mods) != 3 || len(it.Mods[1].IDs) != 1 || it.Mods[2].Kind != "rune" {
		t.Fatal(it, err)
	}
	it, err = Parse("Класс предмета: Кольца\nРедкость: Уникальный\nТест\nЗолотое кольцо\n--------\n{ Уникальное свойство }\nНовый эффект: действует постоянно\n--------\nПримечание: ~b/o 2 divine")
	if err != nil || len(it.Mods) != 1 || it.Mods[0].Text != "Новый эффект: действует постоянно" {
		t.Fatal(it, err)
	}
}

func TestColonModifiers(t *testing.T) {
	it, err := Parse("Item Class: Rings\nRarity: Rare\nAudit\nGold Ring\n--------\n" +
		"Requires: Level 75, 120 Str\nItem Level: 80\n--------\n" +
		"Grants Skill: Decompose\n+94 to maximum Life\n" +
		"{ Rune Modifier }\nBonded: 12(10-15) Life Regeneration per second\n" +
		"--------\nNote: ~b/o 5 divine")
	if err != nil || it.Level != 80 || len(it.Mods) != 3 {
		t.Fatal(it, err)
	}
	for i, id := range []string{"explicit.stat_3945050822", "explicit.stat_3299347043", "rune.stat_1554054340"} {
		if len(it.Mods[i].IDs) != 1 || it.Mods[i].IDs[0] != id {
			t.Fatal(it.Mods[i])
		}
	}
	if r := it.Mods[2].Rolls[0]; r.Value != 12 || r.Range == nil || *r.Range != [2]float64{10, 15} {
		t.Fatal(r)
	}

	it, err = Parse("Класс предмета: Кольца\nРедкость: Редкий\nТест\nЗолотое кольцо\n--------\nВаш максимум сопротивлений: 75%\n+94 к максимуму здоровья")
	if err != nil || len(it.Mods) != 2 || len(it.Mods[0].IDs) != 1 || it.Mods[0].IDs[0] != "explicit.stat_798767971" {
		t.Fatal(it, err)
	}
}

func TestLiteralNumbersAndRanges(t *testing.T) {
	for _, tc := range []struct {
		text, kind, id string
		rolls          int
		value          float64
	}{
		{"+12(10-15) to Armour per 1 Spirit", "rune", "rune.stat_1197632982", 1, 12},
		{"-12 to Deflection Rating per 10 maximum Runic Ward", "rune", "rune.stat_282990844", 1, -12},
		{"5(4-6) to 11(9-12) Fire Thorns damage per 100 maximum Life", "explicit", "explicit.stat_287294012", 2, 8},
		{"Attacks with this Weapon have Added Cold Damage equal to 2% to 6% of maximum Mana", "explicit", "explicit.stat_566086661", 2, 4},
		{"Skills have +2 to Limit", "explicit", "explicit.stat_2942704390", 1, 2},
	} {
		m := ParseMod(tc.text, Mod{Kind: tc.kind})
		if len(m.IDs) != 1 || m.IDs[0] != tc.id || len(m.Rolls) != tc.rolls || m.Value == nil || *m.Value != tc.value || m.Invert {
			t.Fatal(tc.text, m)
		}
	}
	m := ParseMod("Every 10 seconds, gain a random non-damaging Shrine buff for 20 seconds", Mod{Kind: "explicit"})
	if len(m.IDs) != 2 || len(m.Rolls) != 0 || m.Value != nil {
		t.Fatal(m)
	}
	for _, text := range []string{"+12 to Armour per 7 Spirit", "+12 to Armour per 1(1-2) Spirit"} {
		if m := ParseMod(text, Mod{Kind: "rune"}); len(m.IDs) != 0 {
			t.Fatal(m)
		}
	}
	m = ParseMod("Gain Guard equal to 12% of Current Runic Ward for 5 seconds when Effect ends", Mod{Kind: "explicit"})
	if strings.Join(m.Parts, ",") != "guard,guardTime" || m.Value != nil || len(m.Rolls) != 2 || m.Rolls[0].Value != 12 || m.Rolls[1].Value != 5 {
		t.Fatal(m)
	}
}

func TestNoGuessForAmbiguousStats(t *testing.T) {
	for _, tc := range []struct{ kind, text string }{
		{"explicit", "6% увеличение урона от чар неподдерживаемыми умениями за каждые 100 максимума здоровья"},
		{"explicit", "6% уменьшение урона от чар неподдерживаемыми умениями за каждые 100 максимума здоровья"},
		{"implicit", "Attacks cannot inflict Bleeding"},
		{"implicit", "Атаки не могут вызывать кровотечение"},
	} {
		m := ParseMod(tc.text, Mod{Kind: tc.kind})
		if m.Text != tc.text || len(m.IDs) != 0 || m.CandidateID != "" {
			t.Fatal(m)
		}
	}
}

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
