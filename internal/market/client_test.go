package market

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func stub(body string, check func(*http.Request)) *Client {
	c := New()
	c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if check != nil {
			check(req)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return c
}

func TestCurrent(t *testing.T) {
	c := stub(`[{"id":"Standard","rules":[]},{"id":"Hardcore Next","rules":[{"id":"Hardcore"}]},{"id":"Next"},{"id":"Next"},
		{"id":"SSF Next","rules":[{"id":"NoParties"}]},{"id":"Ruthless Next","rules":[{"id":"HardMode"}]},{"id":"Trial","event":true,"rules":[{"id":"HardMode"}]}]`, func(r *http.Request) {
		if r.URL.String() != leaguesURL || r.Method != "GET" || !strings.Contains(r.UserAgent(), "GoOrb") || len(r.Cookies()) != 0 {
			t.Fatal(r)
		}
	})
	names, err := c.Current(t.Context())
	if err != nil || !slices.Equal(names, []string{"Next", "Trial", "Hardcore Next"}) {
		t.Fatal(names, err)
	}
	if names, err := stub(`[{"id":"Standard"},{"id":"Hardcore"}]`, nil).Current(t.Context()); err != nil || names[0] != "Standard" {
		t.Fatal(names, err)
	}
	for _, body := range []string{`[{"id":"a/b"}]`, `[{"id":"a\tb"}]`, `{}`, strings.Repeat(" ", 1<<20+1)} {
		if _, err := stub(body, nil).Current(t.Context()); err == nil {
			t.Fatal("bad response accepted")
		}
	}
}

const overviewFixture = `{"currencyOverviews":[{"type":"Currency","lines":[{"name":"Divine Orb","chaos":180.5,"graph":[0,null,10,20]}]}],
"itemOverviews":[
	{"type":"UniqueArmour","lines":[
		{"name":"Tabula Rasa","variant":"Simple Robe","chaos":4},{"name":"Tabula Rasa","variant":"Simple Robe, 6L","chaos":9,"graph":[]},
		{"name":"Tombfist","variant":"1 Jewel, Steelscale Gauntlets","chaos":5},{"name":"Tombfist","variant":"2 Jewels, Steelscale Gauntlets","chaos":70}]},
	{"type":"UniqueFlask","lines":[{"name":"Progenesis","chaos":300}]},
	{"type":"SkillGem","lines":[{"name":"Arc","variant":"20/20","chaos":3},{"name":"Arc","variant":"21/20c","chaos":60},{"name":"Empower Support","variant":"3","chaos":90}]},
	{"type":"DivinationCard","lines":[{"name":"The Doctor","chaos":800}]},
	{"type":"Map","lines":[{"name":"Map","variant":"T16, Gen-24","chaos":2}]}]}`

func TestPrice(t *testing.T) {
	calls := 0
	c := stub(overviewFixture, func(r *http.Request) {
		calls++
		if r.URL.String() != ninjaURL+"?language=en&league=Hardcore+Next" || r.Body != nil || len(r.Cookies()) != 0 {
			t.Fatal(r)
		}
	})
	for _, tc := range []struct {
		it    item.Item
		price float64 // Zero if there is no unambiguous line.
	}{
		{item.Item{Rarity: "Currency", Base: "Divine Orb"}, 180.5},
		{item.Item{Rarity: "Unique", Name: "Tabula Rasa", Base: "Simple Robe", Links: 6}, 9},
		{item.Item{Rarity: "Unique", Name: "Tabula Rasa", Base: "Simple Robe", Links: 4}, 4},
		{item.Item{Rarity: "Unique", Name: "Tabula Rasa", Base: "Simple Robe", Links: 5}, 0},
		{item.Item{Rarity: "Unique", Name: "Tabula Rasa", Base: "Other Robe"}, 0},
		{item.Item{Rarity: "Unique", Name: "Tombfist", Base: "Steelscale Gauntlets"}, 0},
		{item.Item{Rarity: "Unique", Name: "Progenesis", Base: "Amethyst Flask"}, 300},
		{item.Item{Rarity: "Gem", Base: "Arc", GemLevel: 21, Quality: 20, Corrupted: true}, 60},
		{item.Item{Rarity: "Gem", Base: "Arc", GemLevel: 20, Quality: 17}, 3},
		{item.Item{Rarity: "Gem", Base: "Arc", GemLevel: 1}, 0},
		{item.Item{Rarity: "Gem", Base: "Empower Support", GemLevel: 3, Quality: 5}, 90},
		{item.Item{Rarity: "Divination Card", Base: "The Doctor"}, 800},
	} {
		quote, err := c.Price(t.Context(), Lookup("Hardcore Next", tc.it))
		if tc.price == 0 {
			if !errors.Is(err, ErrNoPrice) {
				t.Errorf("%+v: %v %v", tc.it, quote, err)
			}
			continue
		}
		if err != nil || quote.Price != tc.price || quote.Fetched.IsZero() {
			t.Errorf("%+v: %v %v", tc.it, quote, err)
		}
	}
	if calls != 1 {
		t.Fatal("the overview is not reused", calls)
	}
	quote, err := c.Price(t.Context(), Lookup("Hardcore Next", item.Item{Rarity: "Currency", Base: "Divine Orb"}))
	if err != nil || len(quote.History) != 2 || math.Abs(quote.History[0].Price-180.5*110/120) > 1e-9 || math.Abs(quote.History[1].Price-180.5*100/120) > 1e-9 {
		t.Fatal(quote, err)
	}
	c.DisableNinjaCache(true)
	if _, err := c.Price(t.Context(), Lookup("Hardcore Next", item.Item{Rarity: "Currency", Base: "Divine Orb"})); !errors.Is(err, ErrLimited) {
		t.Fatal("requests are not throttled", err)
	}
	for _, body := range []string{`{}`, `[]`, `{"itemOverviews":[{"type":"Fossil","lines":[]}]}`} {
		if _, err := stub(body, nil).Price(t.Context(), Query{League: "Next", Kind: kindItem, Name: "Divine Orb"}); err == nil || errors.Is(err, ErrNoPrice) {
			t.Fatal(body, err)
		}
	}
}

func TestUnsupportedEstimates(t *testing.T) {
	for _, it := range []item.Item{
		{Rarity: "Rare", Name: "Ember Loop", Base: "Ruby Ring"}, {Rarity: "Magic", Base: "Gold Ring"}, {Rarity: "Normal", Base: "Gold Ring", Level: 84},
		{Rarity: "Unique", Base: "Gold Ring"}, {Rarity: "Unique", Name: "Mageblood", Base: "Heavy Belt", Foulborn: true}, {Rarity: "Normal", Base: "Map", MapTier: 16},
	} {
		if q := Lookup("Standard", it); q != (Query{}) {
			t.Fatal(q)
		}
	}
}

func TestBackoffAndCancel(t *testing.T) {
	c := New()
	calls := 0
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"120"}}, Body: http.NoBody}, nil
	})
	_, err := c.Current(t.Context())
	if !errors.Is(err, ErrLimited) || time.Until(c.retry) < 119*time.Second {
		t.Fatal(err, c.retry)
	}
	_, err = c.Price(t.Context(), Query{League: "Hardcore", Kind: kindItem, Name: "Divine Orb"})
	if !errors.Is(err, ErrLimited) || calls != 1 {
		t.Fatal(err, calls)
	}
	if delay := retryDelay(time.Now().Add(time.Minute).UTC().Format(http.TimeFormat)); delay < 58*time.Second || delay > time.Minute {
		t.Fatal(delay)
	}
	c = New()
	ctx, cancel := context.WithCancel(t.Context())
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		cancel()
		return nil, r.Context().Err()
	})
	if _, err = c.Current(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestMagebloodVariant(t *testing.T) {
	lines := []ninjaLine{{Variant: "2 Flasks, Heavy Belt", Chaos: 20}, {Variant: "4 Flasks, Heavy Belt", Chaos: 40}}
	for _, n := range []string{"2", "4"} {
		it, err := item.Parse("Item Class: Belts\nRarity: Unique\nMageblood\nHeavy Belt\n--------\nLeftmost " + n + " Magic Utility Flasks constantly apply their Flask Effects to you")
		if err != nil {
			t.Fatal(err)
		}
		if line, ok := Lookup("Season", it).match(lines); !ok || line.Variant != n+" Flasks, Heavy Belt" {
			t.Fatal(n, line, ok)
		}
	}
}

func TestLivePrices(t *testing.T) {
	if os.Getenv("GOORB_MARKET_TEST") != "1" {
		t.Skip("requires poe.ninja network access")
	}
	c := New()
	names, err := c.Current(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Log(names)
	belt, err := item.Parse("Item Class: Belts\nRarity: Unique\nMageblood\nHeavy Belt\n--------\nLeftmost 3(2-4) Magic Utility Flasks constantly apply their Flask Effects to you")
	if err != nil {
		t.Fatal(err)
	}
	q := Lookup(names[0], belt)
	if q.Variant != "3 Flasks" {
		t.Fatal(q)
	}
	quote, err := c.Price(t.Context(), q)
	if err != nil || quote.Price <= 0 {
		t.Fatal(err, quote)
	}
	t.Log(q, quote)
}
