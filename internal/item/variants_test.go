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
		{"Eyes of the Greatwolf", "Greatwolf Talisman", "", "+10 to Strength"},
		{"Watcher's Eye", "Prismatic Jewel", "+30% to Critical Strike Multiplier while affected by Anger", "5% increased maximum Life"},
		{"Megalomaniac", "Medium Cluster Jewel", "1 Added Passive Skill is Cremator", ""},
		{"Mageblood", "Heavy Belt", "", "Magic Utility Flasks cannot be Used"},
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
