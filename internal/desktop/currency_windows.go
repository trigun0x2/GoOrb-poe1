package desktop

import (
	"embed"
	"strings"
	"unsafe"
)

//go:embed assets/currency/*.png
var currencyImages embed.FS

type currencySymbol struct {
	image, label string
}

// Trade uses IDs, Exchange uses canonical English names. Several currencies
// have no artwork, so the short label always stays visible.
var currencySymbols = func() map[string]currencySymbol {
	symbols := make(map[string]currencySymbol)
	for _, c := range []struct{ id, name, label string }{
		{"exalted", "Exalted Orb", "Ex"},
		{"chaos", "Chaos Orb", "Chaos"},
		{"divine", "Divine Orb", "Div"},
		{"mirror", "Mirror of Kalandra", "Mirror"},
		{"vaal", "Vaal Orb", "Vaal"},
		{"regal", "Regal Orb", "Regal"},
		{"alch", "Orb of Alchemy", "Alch"},
		{"annul", "Orb of Annulment", "Annul"},
		{"chance", "Orb of Chance", "Chance"},
		{"transmute", "Orb of Transmutation", "Trans"},
		{"aug", "Orb of Augmentation", "Aug"},
		{"gcp", "Gemcutter's Prism", "GCP"},
		{"fusing", "Orb of Fusing", "Fusing"},
		{"alt", "Orb of Alteration", "Alt"},
		{"jewellers", "Jeweller's Orb", "Jeweller"},
		{"chrome", "Chromatic Orb", "Chrome"},
		{"scour", "Orb of Scouring", "Scour"},
		{"regret", "Orb of Regret", "Regret"},
		{"blessed", "Blessed Orb", "Blessed"},
		{"ancient-orb", "Ancient Orb", "Ancient"},
		{"orb-of-unmaking", "Orb of Unmaking", "Unmaking"},
		{"orb-of-binding", "Orb of Binding", "Binding"},
		{"mavens-orb", "Orb of Dominance", "Dominance"},
		{"sacred-orb", "Sacred Orb", "Sacred"},
		{"stacked-deck", "Stacked Deck", "Deck"},
		{"mirror-shard", "Mirror Shard", "Mirror Sh."},
		{"exalted-shard", "Exalted Shard", "Ex Sh."},
		{"chaos-shard", "Chaos Shard", "Chaos Sh."},
		{"portal", "Portal Scroll", "Portal"},
		{"bauble", "Glassblower's Bauble", "Bauble"},
		{"scrap", "Armourer's Scrap", "Scrap"},
		{"whetstone", "Blacksmith's Whetstone", "Whetstone"},
		{"wisdom", "Scroll of Wisdom", "Wisdom"},
		{"fracturing-orb", "Fracturing Orb", "Fracture"},
		{"hinekoras-lock", "Hinekora's Lock", "Lock"},
		{"regal-shard", "Regal Shard", "Regal Sh."},
	} {
		sym := currencySymbol{label: c.label}
		if f, err := currencyImages.Open("assets/currency/" + c.id + ".png"); err == nil {
			sym.image = c.id
			_ = f.Close()
		}
		symbols[c.id] = sym
		symbols[strings.ToLower(c.name)] = sym
	}
	symbols["ex"] = symbols["exalted"]
	symbols["div"] = symbols["divine"]
	symbols["c"] = symbols["chaos"]
	return symbols
}()

func currencyFor(name string) currencySymbol {
	if symbol, ok := currencySymbols[strings.ToLower(strings.TrimSpace(name))]; ok {
		return symbol
	}
	return currencySymbol{label: name}
}

type iconKey struct {
	image string
	size  int
}

// Windows accepts PNG icon resources directly. Only embedded files reach
// the decoder, and all HICONs are owned by this overlay until release.
func (u *overlay) currencyIcon(symbol currencySymbol, size int) uintptr {
	if symbol.image == "" || size <= 0 {
		return 0
	}
	key := iconKey{symbol.image, size}
	if icon, ok := u.currencyIcons[key]; ok {
		return icon
	}
	if u.currencyIcons == nil {
		u.currencyIcons = make(map[iconKey]uintptr)
	}
	var icon uintptr
	if data, err := currencyImages.ReadFile("assets/currency/" + symbol.image + ".png"); err == nil && len(data) > 0 {
		icon, _, _ = iconFromResource.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, uintptr(size), uintptr(size), 0)
	}
	u.currencyIcons[key] = icon
	return icon
}

func (u *overlay) drawCurrencyIcon(symbol currencySymbol, x, y, height, size int) int {
	pixels := u.px(size)
	icon := u.currencyIcon(symbol, pixels)
	if icon == 0 {
		return 0
	}
	top := u.px(y) + (u.px(height)-pixels)/2
	if ok, _, _ := drawIcon.Call(u.dc, uintptr(u.px(x)), uintptr(top), icon, uintptr(pixels), uintptr(pixels), 0, 0, 3); ok == 0 {
		return 0
	}
	return size + 5
}

func (u *overlay) drawPrice(x, y, w, h int, amount, unit string, fg uintptr) {
	symbol := currencyFor(unit)
	label := amount + " " + symbol.label
	const size = 20
	style := 3
	if h == listingHeight {
		style = 7
	}
	space := w - size - 5
	fits := u.textWidth(style, label) <= space
	if !fits {
		style = 2
		fits = u.textWidth(style, label) <= space
	}
	if fits {
		gap := u.drawCurrencyIcon(symbol, x, y, h, size)
		x, w = x+gap, w-gap
	}
	u.text(x, y, w, h, style, fg, label, false)
}
