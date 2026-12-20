package trade

import "github.com/ward-sentry/GoOrb/internal/item"

// The catalogue uses singular names, while clipboard class names are plural.
// Prefer the catalogue to distinguish shield types and other subclasses.
func categoryFor(it item.Item) string {
	kind := it.Category()
	if kind == "" {
		kind = it.Class
	}
	switch kind {
	case "One Hand Sword", "One Hand Swords":
		return "weapon.onesword"
	case "Two Hand Sword", "Two Hand Swords":
		return "weapon.twosword"
	case "One Hand Mace", "One Hand Maces":
		return "weapon.onemace"
	case "Two Hand Mace", "Two Hand Maces":
		return "weapon.twomace"
	case "One Hand Axe", "One Hand Axes":
		return "weapon.oneaxe"
	case "Two Hand Axe", "Two Hand Axes":
		return "weapon.twoaxe"
	case "Bow", "Bows":
		return "weapon.bow"
	case "Crossbow", "Crossbows":
		return "weapon.crossbow"
	case "Spear", "Spears":
		return "weapon.spear"
	case "Staff", "Staves":
		return "weapon.staff"
	case "Warstaff", "Quarterstaves":
		return "weapon.warstaff"
	case "Wand", "Wands":
		return "weapon.wand"
	case "Sceptre", "Sceptres":
		return "weapon.sceptre"
	case "Dagger", "Daggers":
		return "weapon.dagger"
	case "Flail", "Flails":
		return "weapon.flail"
	case "TrapTool", "Traps":
		return "weapon.trap"
	case "Talisman", "Talismans":
		return "weapon.talisman"
	case "Helmet", "Helmets":
		return "armour.helmet"
	case "Body Armour", "Body Armours":
		return "armour.chest"
	case "Boots":
		return "armour.boots"
	case "Gloves":
		return "armour.gloves"
	case "Shield", "Tower Shields":
		return "armour.towershield"
	case "CrestShield", "Crest Shields":
		return "armour.crestshield"
	case "Targe", "Targes":
		return "armour.targe"
	case "Buckler", "Bucklers":
		return "armour.buckler"
	case "Focus", "Foci":
		return "armour.focus"
	case "Quiver", "Quivers":
		return "armour.quiver"
	case "Ring", "Rings":
		return "accessory.ring"
	case "Amulet", "Amulets":
		return "accessory.amulet"
	case "Belt", "Belts":
		return "accessory.belt"
	case "Charm", "Charms":
		return "flask.charm"
	case "Flask", "Life Flasks", "Mana Flasks", "Flasks":
		return "flask"
	case "Map", "Waystones":
		return "map"
	case "TowerAugment", "Tablets", "Precursor Tablets":
		return "map.tablet"
	case "Relic", "Relics":
		return "sanctum.relic"
	case "Jewel", "Jewels":
		return "jewel"
	}
	return ""
}

// Unique names and items without a reliable category keep their exact base.
func (s Search) Category() string {
	switch s.Item.Rarity {
	case "Normal", "Magic", "Rare":
		return categoryFor(s.Item)
	}
	return ""
}

func (s Search) CanFilterRarity() bool {
	switch s.Item.Rarity {
	case "Normal", "Magic", "Rare", "Unique":
		return true
	}
	return false
}

func (s Search) UniqueName() string {
	if s.Item.Rarity == "Unique" && s.Rarity == Unique {
		return s.Item.Name
	}
	return ""
}

func (s Search) HasTradeName() bool {
	it := s.Item
	it.Name = s.UniqueName()
	return !s.SameBase && s.Category() != "" || it.HasTradeName()
}
