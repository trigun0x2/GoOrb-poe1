package trade

import "github.com/ward-sentry/GoOrb/internal/item"

// The catalogue uses singular names, while clipboard class names are plural.
// Prefer the catalogue to distinguish shield types and other subclasses.
func categoryFor(it item.Item) string {
	if it.BodyPart != "" {
		return "viscera." + it.BodyPart
	}
	kind := it.Category()
	if kind == "" {
		kind = it.Class
	}
	switch kind {
	case "One Hand Sword", "One Hand Swords", "Thrusting One Hand Swords":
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
	case "Staff", "Staves":
		return "weapon.staff"
	case "Warstaff", "Warstaves":
		return "weapon.warstaff"
	case "Wand", "Wands":
		return "weapon.wand"
	case "Sceptre", "Sceptres":
		return "weapon.sceptre"
	case "Dagger", "Daggers":
		return "weapon.dagger"
	case "RuneDagger", "Rune Daggers":
		return "weapon.runedagger"
	case "Claw", "Claws":
		return "weapon.claw"
	case "FishingRod", "Fishing Rods":
		return "weapon.rod"
	case "Helmet", "Helmets":
		return "armour.helmet"
	case "Body Armour", "Body Armours":
		return "armour.chest"
	case "Boots":
		return "armour.boots"
	case "Gloves":
		return "armour.gloves"
	case "Shield", "Shields":
		return "armour.shield"
	case "Quiver", "Quivers":
		return "armour.quiver"
	case "Ring", "Rings":
		return "accessory.ring"
	case "Amulet", "Amulets":
		return "accessory.amulet"
	case "Belt", "Belts":
		return "accessory.belt"
	case "Trinket", "Trinkets":
		return "accessory.trinket"
	case "Flask", "Life Flasks", "Mana Flasks", "Hybrid Flasks", "Utility Flasks", "Flasks":
		return "flask"
	case "Tincture", "Tinctures":
		return "tincture"
	case "Map", "Maps":
		return "map"
	case "Idol", "Idols":
		return "idol"
	case "HeistTool":
		return "heistequipment.heisttool"
	case "HeistGear":
		return "heistequipment.heistweapon"
	case "HeistBrooch":
		return "heistequipment.heistreward"
	case "HeistCloak":
		return "heistequipment.heistutility"
	case "HeistContract", "Contracts":
		return "heistmission.contract"
	case "HeistBlueprint", "Blueprints":
		return "heistmission.blueprint"
	case "ClusterJewel":
		return "jewel.cluster"
	case "AbyssJewel", "Abyss Jewels":
		return "jewel.abyss"
	case "Relic", "Relics", "Sanctum Relics":
		return "sanctum.relic"
	case "Jewel", "Jewels":
		return "jewel"
	}
	return ""
}

// Unique names and items without a reliable category keep their exact base.
func (s Search) Category() string {
	if s.Item.BodyPart != "" {
		return categoryFor(s.Item)
	}
	switch s.Item.Rarity {
	case "Normal", "Magic", "Rare":
		return categoryFor(s.Item)
	}
	return ""
}

// The trade site has categories for viscera, but no types for their bases.
func (s Search) CanFilterBase() bool { return s.Category() != "" && s.Item.BodyPart == "" }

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
