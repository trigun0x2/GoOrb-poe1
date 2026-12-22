// Package trade builds search filters and links, and matches imported offers.
package trade

import "github.com/ward-sentry/GoOrb/internal/item"

// ListingMode is the trade site's query.status.option.
type ListingMode string

const (
	Online    ListingMode = "online"
	Instant   ListingMode = "securable"
	Available ListingMode = "available"
)

func (m ListingMode) Normalize() ListingMode {
	if m == Instant || m == Available {
		return m
	}
	return Online
}

type Corruption uint8

const (
	AnyCorruption Corruption = iota
	Corrupted
	Uncorrupted
	NotTwiceCorrupted
)

// Rarity is a trade filter, independent of the copied item's rarity.
type Rarity string

const (
	AnyRarity Rarity = ""
	NonUnique Rarity = "nonunique"
	Normal    Rarity = "normal"
	Magic     Rarity = "magic"
	Rare      Rarity = "rare"
	Unique    Rarity = "unique"
)

// BoundMode follows the order of the four property buttons.
type BoundMode int

const (
	BoundMin BoundMode = iota
	BoundSuggested
	BoundMax
	BoundExact
)

type Search struct {
	Item          item.Item
	Rows          []Row
	Bounds        BoundMode
	Mode          ListingMode
	PriceCurrency string
	SameBase      bool
	CraftBase     bool
	Rarity        Rarity
	Corruption    Corruption
}

// The shortcut and the editable range share one filter.
func (s Search) LevelRow() *Row {
	for i := range s.Rows {
		if s.Rows[i].key == "ilvl" {
			return &s.Rows[i]
		}
	}
	return nil
}

func New(it item.Item) Search {
	return newSearch(it, false)
}

// Craft and inherent exact searches share scope and recommendation rules.
// BoundExact only changes the numerical bounds of the current search.
func (s Search) exactSearch() bool { return s.CraftBase || exactPreset(s.Item) }
