package desktop

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/ward-sentry/GoOrb/internal/trade"
)

const (
	compareLineHeight = 21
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
	add := func(kind, text string) {
		u.compareLines = append(u.compareLines, trade.ListingLine{Kind: kind, Text: text})
	}
	prev := ""
	if dps, ok := u.compared.PhysicalDPS(); ok {
		add("heading", labels["property"])
		add("property", fmt.Sprintf(tr("Physical DPS  %.1f", "Физический DPS  %.1f"), dps))
		prev = "property"
	}
	for _, l := range u.compared.Details {
		if l.Kind != prev {
			add("heading", labels[l.Kind])
			prev = l.Kind
		}
		for text := l.Text; text != ""; {
			line, rest := u.splitLabel(text, limitSideWidth-32)
			add(l.Kind, line)
			text = rest
		}
	}
	if len(u.compareLines) == 0 {
		add("empty", tr("No item properties in the listing", "В ответе нет свойств предмета"))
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
		style, fg := 5, uintptr(white)
		switch line.Kind {
		case "heading":
			style, fg = 6, mint
		case "implicit", "rune", "enchant":
			fg = 0xb3c6ff
		case "fractured":
			fg = gold
		case "desecrated":
			fg = 0xd2acf8
		case "empty":
			fg = dim
		}
		u.text(14, y, w-28, compareLineHeight, style, fg, line.Text, false)
	}
	u.fill(1, h-27, w-2, 26, panel)
	hint := tr("Click the same listing to close", "Нажми на тот же лот, чтобы закрыть")
	if visible < n {
		hint = fmt.Sprintf(tr("Scroll  %d–%d / %d", "Прокрутка  %d–%d / %d"), u.compareOffset+1, u.compareOffset+visible, n)
		u.fill(w-5, 94+visible*compareLineHeight*u.compareOffset/n, 3, max(4, visible*compareLineHeight*visible/n), mint)
	}
	u.text(14, h-27, w-28, 26, 6, dim, hint, false)
}
