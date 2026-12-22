package desktop

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/trade"
)

const (
	compareLineHeight = 24
	compareChrome     = 126
	compareMinHeight  = compareChrome + 4*compareLineHeight
)

func (a *application) sideLimitLines() int {
	if a.ui.limitBar != 0 {
		return 0
	}
	return limitLines(a.snapshots())
}

// Keep the main panel and its hit targets in place when adding a card.
func (a *application) setComparison(lot *trade.Listing) {
	u := &a.ui
	if u.compared == lot {
		return
	}
	u.compared = lot
	u.compareOffset, u.compareHover = 0, false
	u.compareLines = nil
	if !u.visible || a.hwnd == 0 {
		return
	}
	previous := u.sideBox()
	lines := a.sideLimitLines()
	u.prepareComparison()
	if previous == (rect{}) && lot != nil {
		p := point{(u.box.Left + u.box.Right) / 2, (u.box.Top + u.box.Bottom) / 2}
		bounds, _ := screen(p)
		bounds = gameArea(a.game, bounds, p)
		if bounds.Right-bounds.Left < int32(u.px(width)+u.px(limitSideWidth)) {
			a.showPanel(a.prices.origin)
			return
		}
		u.attachSide(bounds, a.prices.origin, lines)
	} else {
		u.layoutSide(previous.Left, lines)
	}
	b := u.windowBox()
	if !a.applySideRegion() {
		slog.Warn("could not update comparison region")
		a.showPanel(a.prices.origin)
		return
	}
	if (previous == (rect{})) != (u.sideBox() == (rect{})) {
		if ok, _, err := setWindowPos.Call(a.hwnd, 0, uintptr(b.Left), uintptr(b.Top), uintptr(b.Right-b.Left), uintptr(b.Bottom-b.Top), 0x14); ok == 0 {
			slog.Warn("could not resize comparison", "error", err)
			a.showPanel(a.prices.origin)
		}
	}
}

type comparisonLine struct {
	trade.ListingLine
	right            trade.ListingLine
	heading, divider bool
}

const comparisonCell = (limitSideWidth - 28) / 2

func (u *overlay) propertyWidth(l trade.ListingLine) int {
	return u.textWidth(6, l.Text) + u.textWidth(6, l.Value) + 18
}

func (u *overlay) prepareComparison() {
	u.compareLines = nil
	if u.compared == nil {
		return
	}
	tr := u.search.Item.Language.Text
	labels := map[string]string{
		"property":   tr("Properties", "Параметры"),
		"implicit":   tr("Implicit", "Собственные свойства"),
		"explicit":   tr("Explicit", "Явные свойства"),
		"fractured":  tr("Fractured", "Расколотые свойства"),
		"desecrated": tr("Desecrated", "Очернённые свойства"),
		"enchant":    tr("Enchants", "Чары"),
		"rune":       tr("Runes", "Руны"),
		"crafted":    tr("Crafted", "Ремесленные свойства"),
		"mutated":    tr("Mutated", "Мутации"),
		"veiled":     tr("Veiled", "Завуалированные свойства"),
	}
	labels["skill"] = tr("Skills", "Умения")
	if dps, ok := u.compared.PhysicalDPS(); ok {
		u.compareLines = append(u.compareLines, comparisonLine{ListingLine: trade.ListingLine{
			Kind: "dps", Text: tr("Physical DPS", "Физический DPS"), Value: fmt.Sprintf("%.1f", dps),
		}})
	}
	prev := ""
	for i := 0; i < len(u.compared.Details); i++ {
		l := u.compared.Details[i]
		if l.Kind == "property" && l.Value != "" && u.propertyWidth(l) <= 2*comparisonCell {
			row := comparisonLine{ListingLine: l}
			if i+1 < len(u.compared.Details) && u.propertyWidth(l) <= comparisonCell {
				next := u.compared.Details[i+1]
				if next.Kind == "property" && next.Value != "" && u.propertyWidth(next) <= comparisonCell {
					row.right = next
					i++
				}
			}
			u.compareLines = append(u.compareLines, row)
			prev = l.Kind
			continue
		}
		if l.Kind != prev && labels[l.Kind] != "" {
			u.compareLines = append(u.compareLines, comparisonLine{ListingLine: trade.ListingLine{Kind: l.Kind, Text: labels[l.Kind]}, heading: true})
		}
		divider := prev == l.Kind
		prev = l.Kind
		for text := strings.TrimSpace(l.Text + " " + l.Value); text != ""; {
			line, rest := u.wrapLabel(text, limitSideWidth-40, 3)
			u.compareLines = append(u.compareLines, comparisonLine{ListingLine: trade.ListingLine{Kind: l.Kind, Text: line}, divider: divider})
			text, divider = rest, false
		}
	}
	if len(u.compareLines) == 0 {
		u.compareLines = append(u.compareLines, comparisonLine{ListingLine: trade.ListingLine{Kind: "empty", Text: tr("No item properties in the listing", "В ответе нет свойств предмета")}})
	}
}

func comparisonAccent(kind string) uintptr {
	switch kind {
	case "implicit":
		return listingGreen
	case "explicit", "fractured":
		return gold
	case "desecrated", "mutated":
		return 0xd2acf8
	case "crafted", "enchant":
		return listingBlue
	default:
		return 0x63e0e5
	}
}

func (u *overlay) drawComparisonCell(x, y, w int, l trade.ListingLine) {
	u.fill(x, y, w, compareLineHeight-1, panel)
	v := u.textWidth(6, l.Value) + 2
	u.text(x+5, y, w-v-13, compareLineHeight, 6, white, l.Text, false)
	u.text(x+w-v-5, y, v, compareLineHeight, 6, mint, l.Value, false)
}

func (u *overlay) drawComparisonLine(y int, l comparisonLine) {
	const w = limitSideWidth
	switch {
	case l.Kind == "dps":
		u.text(14, y, w-144, compareLineHeight, 3, white, l.Text, false)
		v := min(120, u.textWidth(1, l.Value)+2)
		u.text(w-19-v, y, v, compareLineHeight, 1, mint, l.Value, false)
	case l.Kind == "property" && l.Value != "":
		if l.right.Value == "" {
			u.drawComparisonCell(14, y, 2*comparisonCell, l.ListingLine)
		} else {
			u.drawComparisonCell(14, y, comparisonCell-1, l.ListingLine)
			u.drawComparisonCell(14+comparisonCell, y, comparisonCell, l.right)
		}
	case l.Kind == "empty":
		u.text(14, y, w-28, compareLineHeight, 2, dim, l.Text, false)
	default:
		accent := comparisonAccent(l.Kind)
		if l.heading {
			u.fill(14, y+4, 3, compareLineHeight-4, accent)
			u.text(26, y+2, w-40, compareLineHeight, 3, accent, l.Text, false)
			return
		}
		u.fill(14, y, 3, compareLineHeight, accent)
		if l.divider {
			u.fill(26, y, w-40, 1, lineColor)
		}
		u.rollText(u.area(26, y, w-40, compareLineHeight), l.Text, 5, white, mint)
	}
}

func (u *overlay) drawComparison() {
	x := u.compared
	if x == nil {
		return
	}
	tr := u.search.Item.Language.Text
	w := limitSideWidth
	h := (int(u.compareSide.Bottom-u.compareSide.Top)*96 + u.dpi - 1) / u.dpi
	u.fill(0, 0, w, h, lineColor)
	u.fill(1, 1, w-2, h-2, dark)
	u.fill(1, 1, w-2, titleHeight-1, panel)
	u.text(14, 0, w-168, titleHeight, 3, mint, x.Seller, false)
	u.drawPrice(w-148, 0, 112, titleHeight, fmt.Sprintf("%g", x.Amount), x.Currency, white)
	u.text(w-36, 0, 36, titleHeight, 1, dim, "×", true)
	name, base := x.Title()
	if name == "" {
		name, base = base, ""
	}
	if name == "" {
		name = tr("Listed item", "Предмет из лота")
	}
	u.text(14, 39, w-28, 25, 7, gold, name, false)
	var meta []string
	if base != "" && base != name {
		meta = append(meta, base)
	}
	if level := x.ItemLevel(); level > 0 {
		meta = append(meta, fmt.Sprintf(tr("iLvl %d", "Ур. %d"), level))
	}
	if x.Corrupted() {
		meta = append(meta, tr("Corrupted", "Осквернено"))
	}
	u.text(14, 64, w-28, 20, 2, dim, strings.Join(meta, "  ·  "), false)
	u.fill(14, 89, w-28, 1, lineColor)
	n := len(u.compareLines)
	visible := min(n, max(1, (h-compareChrome+1)/compareLineHeight))
	u.compareOffset = min(u.compareOffset, n-visible)
	for i, line := range u.compareLines[u.compareOffset : u.compareOffset+visible] {
		y := 94 + i*compareLineHeight
		u.drawComparisonLine(y, line)
	}
	u.fill(1, h-27, w-2, 26, panel)
	hint := tr("Click the same listing to close", "Нажми на тот же лот, чтобы закрыть")
	if visible < n {
		hint = fmt.Sprintf(tr("Scroll  %d–%d / %d", "Прокрутка  %d–%d / %d"), u.compareOffset+1, u.compareOffset+visible, n)
		u.fill(w-5, 94+visible*compareLineHeight*u.compareOffset/n, 3, max(4, visible*compareLineHeight*visible/n), mint)
	}
	u.text(14, h-27, w-28, 26, 6, dim, hint, false)
}
