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

// FilterModifierTiers.vue, with alwaysShowTier enabled. A missing tier
// stays absent, even when a value happens to be a perfect roll.
func tierBadge(it item.Item, r *trade.Row) badge {
	if r.Tier <= 0 || !r.Available() {
		return badge{}
	}
	category := it.Category()
	switch it.Class {
	case "Waystones", "Maps", "Map", "Tablets", "Tablet", "Precursor Tablets", "Precursor Tablet":
		return badge{}
	case "Jewels", "Cluster Jewels", "Memory Lines", "Memory Line":
		category = "Jewel"
	}
	switch category {
	case "Map", "Tablet", "TowerAugment":
		return badge{}
	}
	regular := !r.Variant && (r.Kind == "explicit" || r.Kind == "desecrated" || r.Kind == "fractured" || r.Kind == "crafted" || r.Kind == "pseudo" || r.Kind == "property")
	label := fmt.Sprintf(it.Language.Text("Tier %d", "Ур %d"), r.Tier)
	if !regular || category == "Jewel" || category == "ClusterJewel" || category == "MemoryLine" {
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
	if !r.Available() {
		return badge{tr("unmapped", "нет фильтра"), dark, dim, dark}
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

func (u *overlay) rounded(x, y, w, h int, rgb uintptr) {
	r := u.area(x, y, w, h)
	brush, _, _ := stockObject.Call(18) // DC_BRUSH
	pen, _, _ := stockObject.Call(8)    // NULL_PEN
	oldBrush, _, _ := selectObject.Call(u.dc, brush)
	oldPen, _, _ := selectObject.Call(u.dc, pen)
	brushColor.Call(u.dc, color(rgb))
	diameter := uintptr(u.px(8))
	roundRect.Call(u.dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right+1), uintptr(r.Bottom+1), diameter, diameter)
	selectObject.Call(u.dc, oldPen)
	selectObject.Call(u.dc, oldBrush)
}

func (u *overlay) drawBadges(l filterLine, end int) int {
	stack := l.tag.label != "" && l.tier.label != ""
	left := end
	for i, b := range []badge{l.tier, l.tag} {
		if b.label == "" {
			continue
		}
		if b.fg == 0 && b.bg != tierGold {
			b.fg = dim
		}
		w := u.textWidth(6, b.label) + 8
		x := end - w - 6
		left = min(left, x)
		y := l.top + (l.height-16)/2
		if stack {
			y += 20*i - 10
		}
		if b.border != b.bg {
			u.rounded(x-1, y-1, w+2, 18, b.border)
		}
		u.rounded(x, y, w, 16, b.bg)
		u.text(x, y, w, 16, 6, b.fg, b.label, true)
	}
	return left - 4
}
