package item

import (
	"strings"
	"testing"
)

func TestVariantCatalogue(t *testing.T) {
	known := map[string]bool{}
	for _, s := range stats {
		for _, id := range s.ids {
			known[id] = true
		}
	}
	lines := 0
	for line := range strings.Lines(variantRows) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) != 3 || f[0] == "" || !bases[f[1]] || !known[f[2]] {
			t.Fatalf("unresolved variant %q", line)
		}
		lines++
	}
	if lines == 0 || len(variantIDs) != lines {
		t.Fatal("empty or duplicate choices")
	}
}

func TestUniqueChoices(t *testing.T) {
	for _, tc := range []struct{ name, base, choice, ordinary string }{
		{"Against the Darkness", "Time-Lost Diamond", "Small Passive Skills in Radius also grant 8 to maximum Life", "+8 to maximum Life"},
		{"Cursecarver", "Acrid Wand", "+4 to Level of Despair Skills", "40% more Spell Damage"},
		{"Darkness Enthroned", "Fine Belt", "This item gains bonuses from Socketed Items as though it was a Helmet", "75% increased effect of Socketed Augment Items"},
		{"Flesh Crucible", "Diamond", "12% less maximum Mana", "Historic"},
		{"From Nothing", "Diamond", "Passives in Radius of Oasis can be Allocated without being connected to your tree", "Historic"},
		{"Grip of Kulemak", "Abyssal Signet", "15% faster Curse Activation", "20% reduced Light Radius"},
		{"Heart of the Well", "Diamond", "Gain 1 Rage on Melee Hit", "Historic"},
		{"Heroic Tragedy", "Timeless Jewel", "Remembrancing 500 songworthy deeds by the line of Medved", "Historic"},
		{"Loreweave", "Ornate Ringmail", "Gain 12% of Damage as Extra Chaos Damage", "+25 to maximum Mana"},
		{"Mastered Domain", "Irradiated Tablet", "Map also counts as a Water Map", "+10 to maximum Life"},
		{"Megalomaniac", "Diamond", "Allocates Barbaric Strength", "Historic"},
		{"Morior Invictus", "Grand Regalia", "+12 to maximum Mana per Socket filled", "+12 to maximum Mana"},
		{"Pale Sovereign's Demand", "Diamond", "Grants Lesser Vitae Affinity", "Historic"},
		{"Prism of Belief", "Diamond", "+2 to Level of all Arc Skills", "Historic"},
		{"Rite of Passage", "Golden Charm", "Possessed by Spirit Of The Owl for 15 seconds on use", "+15 to maximum Mana"},
		{"Runeseeker's Call", "Runic Fork", "", "100% increased effect of Socketed Runes"},
		{"Runeseeker's Call", "Runemastered Runic Fork", "", "Only Runes can be Socketed in this item"},
		{"Split Personality", "Ruby", "Can Allocate Passive Skills from the Warrior's starting point", "Historic"},
		{"The Unborn Lich", "Ravenous Staff", "100% increased Chaos Damage (desecrated)", "65% increased Desecrated Modifier magnitudes"},
		{"Undying Hate", "Timeless Jewel", "Glorifying the defilement of 100 souls in tribute to Kulemak", "Historic"},
		{"Voices", "Sapphire", "Allocates 3 Sinister Jewel sockets", "Historic"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it := Item{Rarity: "Unique", Name: tc.name, Base: tc.base}
			for _, text := range []string{tc.choice, tc.ordinary} {
				if text == "" {
					continue
				}
				m := it.ParseMod(text, Mod{Kind: "explicit"})
				if len(m.IDs) == 0 || it.Variant(m) != (text == tc.choice) {
					t.Errorf("%s: ids %v, variant %v", text, m.IDs, it.Variant(m))
				}
				rare := it
				rare.Rarity = "Rare"
				if rare.Variant(m) {
					t.Error("rare treated as unique")
				}
			}
		})
	}
}
