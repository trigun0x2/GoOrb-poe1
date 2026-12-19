package main

import (
	"fmt"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const tierGold = 0xecc94b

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
	case "explicit":
		if it.Rarity != "Unique" {
			return badge{tr("explicit", "свойство"), dark, 0x718096, dark}
		}
	case "desecrated":
		return badge{tr("Desecrated", "Очернённый"), 0x22543d, 0xf0fff4, 0x22543d}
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

func (u *overlay) drawBadges(l filterLine, continuation string) {
	x, y := labelLeft, l.top+31
	tierWidth := 0
	if l.tier.label != "" {
		tierWidth = u.textWidth(6, l.tier.label) + 8
	}
	w := u.textWidth(6, l.tag.label)
	if w > 0 && l.tag.bg != dark {
		w += 8
	}
	if continuation != "" {
		right := sliderLeft - 8
		if !l.slider {
			right = width - margin
		}
		if tierWidth > 0 {
			right -= tierWidth + 8
		}
		if w > 0 {
			right -= w + 8
		}
		u.modifierText(l.top+21, right, continuation, white)
		x = right + 8
		y += 4
	}
	if b := l.tag; b.label != "" {
		if b.bg != dark {
			u.rounded(x, y, w, 12, b.bg)
		}
		u.text(x, y-2, w, 16, 6, b.fg, b.label, true)
		x += w + 8
	}
	if b := l.tier; tierWidth > 0 {
		if b.border != b.bg {
			u.rounded(x-1, y-1, tierWidth+2, 14, b.border)
		}
		u.rounded(x, y, tierWidth, 12, b.bg)
		u.text(x, y-2, tierWidth, 16, 6, b.fg, b.label, true)
	}
}
