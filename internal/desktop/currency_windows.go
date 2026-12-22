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

// Trade uses IDs, Exchange uses canonical English names. Some tiers share
// artwork, so the short label stays visible even when the icon loads.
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
		{"artificers", "Artificer's Orb", "Artificer"},
		{"bauble", "Glassblower's Bauble", "Bauble"},
		{"scrap", "Armourer's Scrap", "Scrap"},
		{"whetstone", "Blacksmith's Whetstone", "Whetstone"},
		{"etcher", "Arcanist's Etcher", "Etcher"},
		{"wisdom", "Scroll of Wisdom", "Wisdom"},
		{"fracturing-orb", "Fracturing Orb", "Fracture"},
		{"hinekoras-lock", "Hinekora's Lock", "Lock"},
		{"cryptic-key", "Cryptic Key", "Key"},
		{"lesser-jewellers-orb", "Lesser Jeweller's Orb", "L. Jeweller"},
		{"greater-jewellers-orb", "Greater Jeweller's Orb", "G. Jeweller"},
		{"perfect-jewellers-orb", "Perfect Jeweller's Orb", "P. Jeweller"},
		{"regal-shard", "Regal Shard", "Regal Sh."},
		{"transmutation-shard", "Transmutation Shard", "Trans Sh."},
		{"chance-shard", "Chance Shard", "Chance Sh."},
		{"artificers-shard", "Artificer's Shard", "Artif. Sh."},
	} {
		sym := currencySymbol{c.id, c.label}
		symbols[c.id] = sym
		symbols[strings.ToLower(c.name)] = sym
		switch c.id {
		case "exalted", "chaos", "regal", "transmute", "aug":
			for _, tier := range []string{"Greater", "Perfect"} {
				name := strings.ToLower(tier + " " + c.name)
				variant := currencySymbol{c.id, tier[:1] + ". " + c.label}
				symbols[name] = variant
				symbols[strings.ReplaceAll(name, " ", "-")] = variant
			}
		}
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
