package desktop

import (
	"fmt"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const tierGold = gold

type badge struct {
	label          string
	bg, fg, border uintptr
}

// Gold compares equipment affixes. A tier on a socketable or a unique
// variant is descriptive only and does not indicate a top equipment roll.
func comparableTier(it item.Item, r *trade.Row) bool {
	if r.Variant {
		return false
	}
	switch it.Class {
	case "Jewels", "Cluster Jewels", "Memory Lines", "Memory Line":
		return false
	}
	switch it.Category() {
	case "Jewel", "ClusterJewel", "MemoryLine":
		return false
	}
	switch r.Kind {
	case "explicit", "desecrated", "fractured", "crafted", "pseudo", "property":
		return true
	}
	return false
}

func tierBadge(it item.Item, r *trade.Row) badge {
	if r.Tier <= 0 || !r.Available() {
		return badge{}
	}
	switch it.Class {
	case "Waystones", "Maps", "Map", "Tablets", "Tablet", "Precursor Tablets", "Precursor Tablet":
		return badge{}
	}
	switch it.Category() {
	case "Map", "Tablet", "TowerAugment":
		return badge{}
	}
	label := fmt.Sprintf(it.Language.Text("Tier %d", "Ур %d"), r.Tier)
	if !comparableTier(it, r) {
		if r.Tier < 2 {
			return badge{}
		}
		return badge{label, lineColor, 0, 0}
	}
	switch r.Tier {
	case 1:
		return badge{label, tierGold, 0, tierGold}
	case 2:
		return badge{label, dark, tierGold, tierGold}
	default:
		return badge{label, lineColor, 0, lineColor}
	}
}

func sourceBadge(it item.Item, r *trade.Row) badge {
	tr := it.Language.Text
	if r.Local() {
		return badge{tr("Local", "Локально"), dark, mint, dark}
	}
	if r.Pending {
		return badge{tr("unconfirmed", "не подтверждено"), dark, dim, dark}
	}
	if !r.Available() {
		return badge{tr("No Trade ID", "Нет ID Trade"), dark, dim, dark}
	}
	switch it.Base {
	case "Chronicle of Atzoatl", "Mirrored Tablet", "Filled Coffin":
		return badge{}
	}
	if r.Variant {
		return badge{tr("variant", "вариант"), 0xb7791f, 0xfffff0, 0xb7791f}
	}
	switch r.Kind {
	case "implicit":
		return badge{tr("implicit", "собственное"), dark, 0x718096, dark}
	case "desecrated":
		return badge{tr("Desecrated", "Очерн."), 0x22543d, 0xf0fff4, 0x22543d}
	case "crafted":
		return badge{tr("crafted", "мастер"), 0x3182ce, 0xebf8ff, 0x3182ce}
	case "rune":
		return badge{tr("Augment", "усилителей"), 0x3182ce, 0xebf8ff, 0x3182ce}
	case "fractured":
		return badge{tr("fractured", "расколотый"), 0xf6e05e, 0, 0xf6e05e}
	case "enchant":
		return badge{tr("enchant", "зачарование"), 0x805ad5, 0xfaf5ff, 0x805ad5}
	}
	return badge{}
}

func (u *overlay) drawBadges(l *filterLine, end int) int {
	stack := l.tag.label != "" && l.tier.label != ""
	left := end
	for i, b := range []badge{l.tier, l.tag} {
		if b.label == "" {
			continue
		}
		if b.fg == 0 && b.bg != tierGold {
			b.fg = dim
		}
		r := &u.search.Rows[l.index]
		changeable := i == 1 && r.CanSwitchSource()
		var w int
		if changeable {
			// Keep both edges fixed when the shorter Any label replaces the source.
			w = max(66, u.textWidth(6, b.label+" ›")+8)
			if r.FilterSource() == "any" {
				b = badge{u.search.Item.Language.Text("Any", "Любой"), selected, mint, selected}
			}
			b.label += " ›"
			if u.hoverSource == r {
				b.border = mint
			}
		} else {
			w = u.textWidth(6, b.label) + 8
		}
		x := end - w - 6
		left = min(left, x)
		y := l.top + (l.height-16)/2
		if stack {
			y += 20*i - 10
		}
		if changeable {
			l.sourceBox = rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: int32(y + 16)}
		}
		if b.border != b.bg {
			u.rounded(x-1, y-1, w+2, 18, b.border)
		}
		u.rounded(x, y, w, 16, b.bg)
		u.text(x, y, w, 16, 6, b.fg, b.label, true)
	}
	return left - 4
}
