package trade

import (
	_ "embed"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/item"
)

// Passive IDs with recipes containing none of Isolation, Ferocity or Contempt.
// Source: PathOfBuildingCommunity/PathOfBuilding-PoE2, TreeData/1_0/tree.lua.
// Unknown recipes stay visible.
//
//go:embed ordinary_anoints.txt
var recipeIDs string

var ordinaryRecipes = func() map[string]bool {
	ids := make(map[string]bool)
	for id := range strings.FieldsSeq(recipeIDs) {
		ids["enchant.stat_2954116742|"+id] = true
	}
	return ids
}()

func modifiable(it item.Item) bool {
	return !it.Corrupted && !it.Mirrored && !it.Sanctified && !it.Unidentified
}

func ordinaryAnoint(it item.Item, m item.Mod) bool {
	return m.Kind == "enchant" && len(m.IDs) == 1 && modifiable(it) && ordinaryRecipes[m.IDs[0]]
}

const cannonID = "implicit.stat_3663551379"

func (s Search) excludeCannon() bool {
	return s.Category() == "weapon.crossbow" && !s.SameBase && s.Item.Base != "Trarthan Cannon"
}

func levelCap(category string) int {
	switch category {
	case "weapon.wand", "weapon.staff":
		return 81
	case "sanctum.relic":
		return 80
	case "map", "jewel", "map.tablet":
		return 1
	}
	return 82
}

func (s Search) CanCraftBase() bool {
	it, c := s.Item, s.Category()
	if (it.Rarity != "Rare" && it.Rarity != "Magic") || c == "" || exactPreset(it) || !modifiable(it) || it.Quality == 20 {
		return false
	}
	return it.Fractured || it.Quality > 20 || socketsSelected(it) || c == "jewel" && it.Rarity == "Magic" || it.Level > 0 && it.Level >= levelCap(c)-15
}

func (s Search) BaseSearch() Search {
	if !s.CanCraftBase() {
		return s
	}
	base := newSearch(s.Item, true)
	base.Mode, base.PriceCurrency = s.Mode, s.PriceCurrency
	base.SetBounds(s.Bounds)
	return base
}

const (
	emptyAffix  = "pseudo.pseudo_number_of_empty_affix_mods"
	emptyPrefix = "pseudo.pseudo_number_of_empty_prefix_mods"
	emptySuffix = "pseudo.pseudo_number_of_empty_suffix_mods"
)

// Only advanced copies identify affixes. A two-line hybrid modifier uses a
// single slot, and unlabelled clipboard lines cannot tell us the count.
func (s *Search) addCraftFilters() {
	it, c := s.Item, s.Category()
	if !modifiable(it) || c == "" || c == "map" || it.Prefixes+it.Suffixes == 0 || it.Rarity != "Rare" && it.Rarity != "Magic" {
		return
	}

	p, q := freeSlots(it, c)
	if p < 0 || q < 0 || p+q == 0 {
		return
	}
	tr := it.Language.Text
	add := func(id, label string, count int, primary bool) {
		if count == 0 {
			return
		}
		active := primary && s.exactSearch()
		reason := ExtraAffix
		if active {
			reason = Visible
		}
		s.Rows = append(s.Rows, Row{Label: label + "  " + format(float64(count)), Kind: "affix", ids: []string{id}, value: new(float64(count)), Better: 1, Enabled: active, HiddenBy: reason, noTolerance: true})
	}
	if p > 0 && q > 0 {
		add(emptyAffix, tr("Empty modifiers", "Свободные свойства"), p+q, true)
	}
	add(emptyPrefix, tr("Empty prefixes", "Свободные префиксы"), p, q == 0)
	add(emptySuffix, tr("Empty suffixes", "Свободные суффиксы"), q, p == 0)
}

func freeSlots(it item.Item, c string) (int, int) {
	capacity := 3
	if it.Rarity == "Magic" {
		capacity = 1
	} else if c == "jewel" || c == "sanctum.relic" || c == "map.tablet" {
		capacity = 2
	}
	p, q := capacity-it.Prefixes, capacity-it.Suffixes
	for _, m := range it.Mods {
		switch statID(m) {
		case "3182714256":
			p += int(signedSpan(m).value)
		case "718638445":
			q += int(signedSpan(m).value)
		}
	}

	return p, q
}
