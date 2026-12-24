package desktop

import (
	"runtime"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/market"
)

func TestCurrencySymbols(t *testing.T) {
	for i, id := range []string{"chaos", "divine", "exalted"} {
		sym := currencyFor(id)
		if sym.image != id || currencyFor(market.Units[i]) != sym || currencyFor(symbols[i]) != sym {
			t.Fatalf("inconsistent currency %s: %+v", id, sym)
		}
	}
	if got := currencyFor("unlisted"); got.image != "" || got.label != "unlisted" {
		t.Fatal(got)
	}
	for _, id := range []string{"fusing", "Orb of Unmaking"} {
		if got := currencyFor(id); got.image != "" || got.label == "" || got.label == id {
			t.Fatal(got)
		}
	}
}

func TestCurrencyIcons(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var u overlay
	defer u.release()
	if u.currencyIcon(currencyFor("../exalted"), 20) != 0 || len(u.currencyIcons) != 0 {
		t.Fatal("unknown currency loaded a resource")
	}
	files, err := currencyImages.ReadDir("assets/currency")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, dpi := range []int{96, 120, 144, 192} {
		u.prepare(dpi, 800)
		if len(u.currencyIcons) != 0 {
			t.Fatal("stale icons after DPI change")
		}
		for key, sym := range currencySymbols {
			icon := u.currencyIcon(sym, u.px(20))
			if sym.image == "" {
				if icon != 0 {
					t.Fatal("unexpected icon", key)
				}
				continue
			}
			if icon == 0 || u.currencyIcon(sym, u.px(20)) != icon {
				t.Fatal(key, dpi, icon)
			}
		}
		if len(u.currencyIcons) != len(files) {
			t.Fatal(len(u.currencyIcons), len(files))
		}
	}
}
