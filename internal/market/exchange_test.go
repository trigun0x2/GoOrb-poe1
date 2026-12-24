package market

import (
	"context"
	"math"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestExchangeCatalogue(t *testing.T) {
	for _, raw := range []string{
		"Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 7/10",
		"Item Class: Stackable Currency\nRarity: Currency\nDeafening Essence of Woe",
		"Item Class: Map Fragments\nRarity: Normal\nSimulacrum",
		"Item Class: Divination Cards\nRarity: Divination Card\nThe Doctor",
		"Класс предмета: Валюта\nРедкость: Валюта\nСфера хаоса",
	} {
		it, err := item.Parse(raw)
		if name := ExchangeItem(it); err != nil || name == "" || !HasHistoryID(name) {
			t.Error(raw, name, err)
		}
	}
	for name, id := range map[string]string{
		"Chaos Orb": "Metadata/Items/Currency/CurrencyRerollRare", "Divine Orb": "Metadata/Items/Currency/CurrencyModValues", "Exalted Orb": "Metadata/Items/Currency/CurrencyAddModToRare",
	} {
		if exchangeNames[id] != name {
			t.Error(name, exchangeNames[id])
		}
	}
	if ExchangeItem(item.Item{Base: "Ruby Ring", Rarity: "Rare"}) != "" {
		t.Fatal("ordinary equipment")
	}
}

func TestExchangeTradeTags(t *testing.T) {
	const body = `{"next_change_id":1797710400,"markets":[{"league":"Season","market_pair":["chaos","divine"],"volume_traded":{"chaos":1800,"divine":10}}]}`
	h, err := stub(body, nil).Exchange(t.Context(), time.Unix(1797706800, 0))
	if err != nil || h.ChaosValue("Season", "Divine Orb") != 180 || h.ChaosValue("Season", "Chaos Orb") != 1 || h.HasRates("Hardcore Season", "Divine Orb") {
		t.Fatal(h, err)
	}
}

func TestExchangeHistory(t *testing.T) {
	hour := time.Unix(1797706800, 0)
	const body = `{"next_change_id":1797710400,"markets":[{"league":"Season","market_pair":["Metadata/Items/Currency/CurrencyAddModToRare","Metadata/Items/Currency/CurrencyRerollRare"],"volume_traded":{"Metadata/Items/Currency/CurrencyAddModToRare":10,"Metadata/Items/Currency/CurrencyRerollRare":3090},"highest_ratio":{"unused":1}},{"league":"Season","market_pair":["Metadata/Items/Currency/CurrencyAddModToRare","Metadata/Items/Currency/CurrencyModValues"],"volume_traded":{}}]}`
	h, e := stub(body, func(r *http.Request) {
		if r.URL.String() != "https://web.poecdn.com/api/currency-exchange/1797706800" || len(r.Cookies()) != 0 || r.Method != "GET" {
			t.Fatal(r.URL)
		}
	}).Exchange(t.Context(), hour)
	if e != nil || !h.Hour.Equal(hour) {
		t.Fatal(e, h)
	}
	r := h.Compare(nil, "Season", Units[2], 0, false, hour)
	if r[0].Price != 309 || !r[0].Estimated || r[0].Best || r[1].Price != 0 || r[2].Price != 1 || r[2].Best {
		t.Fatal(r)
	}
	if h.Compare(nil, "Season", Units[0], 1, true, hour)[2].Price != 1.0/309 || h.Compare(nil, "Hardcore Season", Units[2], 0, false, hour)[0].Price != 0 {
		t.Fatal("inverse or league")
	}
	if _, err := stub(strings.Replace(body, "1797710400", "1797706800", 1), nil).Exchange(t.Context(), hour); err == nil {
		t.Fatal("stale hour")
	}
}

func TestExchangeBook(t *testing.T) {
	now := time.Now()
	b := Book{}
	h := History{}
	set := func(asset, unit int, buy bool, raw string) {
		if e := b.Set("Soft", Units[asset], unit, buy, raw, now); e != nil {
			t.Fatal(e)
		}
	}
	set(2, 0, false, "1:320")
	set(2, 0, true, "1:321")
	set(2, 1, false, "20")
	set(2, 1, true, "20,5")
	set(1, 0, false, "15")
	set(1, 0, true, "15.5")
	sell := h.Compare(b, "Soft", Units[2], 0, false, now)
	buy := h.Compare(b, "Soft", Units[2], 0, true, now)
	if sell[0].Price != 320 || sell[1].Equivalent != 300 || !sell[0].Best || sell[2].Best || sell[1].Estimated {
		t.Fatal(sell)
	}
	if math.Abs(buy[0].Price-321) > 1e-8 || math.Abs(buy[1].Equivalent-317.75) > 1e-8 || !buy[1].Best || buy[0].Best || buy[2].Best {
		t.Fatal(buy)
	}
	if x := h.Compare(b, "Soft", Units[0], 1, false, now); x[2].Price != 1.0/321 {
		t.Fatal(x)
	}
	if x := h.Compare(b, "Hard", Units[2], 0, false, now); x[0].Price != 0 {
		t.Fatal(x)
	}
	for _, s := range []string{"1:", "0", "0:2", "NaN", "Inf", "-1", "1:2:3"} {
		if b.Set("Soft", Units[2], 0, false, s, now) == nil {
			t.Fatal(s)
		}
	}
	set(2, 0, true, "")
	converted := h.Compare(b, "Soft", Units[2], 0, true, now)
	if row := converted[0]; !row.ManualAt.IsZero() || row.Via != "Divine Orb" || math.Abs(row.Price-317.75) > 1e-8 || row.Best || converted[1].Best {
		t.Fatal("deleted quote should fall back to a conversion, without double-counting", converted)
	}
	b.Prune(now.Add(ManualTTL))
	if len(b) > 0 {
		t.Fatal(b)
	}
}

func TestLiveExchange(t *testing.T) {
	if os.Getenv("GOORB_EXCHANGE_TEST") != "1" {
		t.Skip("requires public hourly digest")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	h, e := New().Exchange(ctx, time.Now().UTC().Truncate(time.Hour).Add(-time.Hour))
	if e != nil {
		t.Fatal(e)
	}
	r := h.Compare(nil, "Standard", Units[2], 0, true, time.Now())
	if r[0].Price <= 0 || r[1].Price <= 0 {
		t.Fatal(r)
	}
	t.Log(h.Hour, len(h.Rates), r)
	// Flag newly traded assets when checking the catalogue against a live digest.
	known := make(map[string]bool)
	for name := range exchangeItems {
		known[name] = true
	}
	for _, rates := range h.Rates {
		for id := range rates {
			if !known[id] {
				t.Errorf("missing from exchange.tsv: %s", id)
				known[id] = true
			}
		}
	}
}
