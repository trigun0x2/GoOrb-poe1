package market

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

const NinjaHost = "poe.ninja"
const ninjaURL = "https://" + NinjaHost + "/poe1/api/economy/current/dense/overviews"

// One download covers the whole league. The site itself updates less often.
const ninjaTTL = 30 * time.Minute

type ninjaLine struct {
	Name, Variant string
	Chaos         float64
	Graph         []*float64 // Daily change in percent, ending with the current price.
}

type ninjaKey struct{ kind, name string }

type ninjaCache struct {
	mu       sync.Mutex
	disabled bool
	league   string
	fetched  time.Time
	lines    map[ninjaKey][]ninjaLine
}

const (
	kindUnique = "unique"
	kindGem    = "gem"
	kindCard   = "card"
	kindItem   = "item"
)

// Query identifies one line of the overview. It never contains modifiers.
type Query struct {
	League, Kind, Name, Base, Variant string
	Links                             int
}

func Lookup(league string, it item.Item) Query {
	if !it.HasTradeName() {
		return Query{}
	}
	q := Query{League: league, Name: it.Base}
	switch it.Rarity {
	case "Unique":
		// Changed modifiers make these a different item.
		if it.Name == "" || it.Foulborn || it.Vestigial {
			return Query{}
		}
		q.Kind, q.Name, q.Base = kindUnique, it.Name, it.Base
		switch it.Category() {
		case "Flask", "Relic", "Map":
			q.Base = "" // The overview does not state the base type.
		}
		if it.Links >= 5 {
			q.Links = it.Links
		}
		if it.Name == "Mageblood" {
			q.Variant = flaskVariant(it)
		}
	case "Gem":
		q.Kind, q.Variant = kindGem, gemVariant(it)
	case "Divination Card":
		q.Kind = kindCard
	case "Currency", "Normal":
		if it.Rarity == "Normal" && it.Level > 0 || it.Category() == "Map" {
			return Query{}
		}
		q.Kind = kindItem
	default:
		return Query{}
	}
	return q
}

const magebloodFlasks = "explicit.stat_2388347909"

// Mageblood is priced by the number of flasks it applies.
func flaskVariant(it item.Item) string {
	for _, m := range it.Mods {
		if slices.Contains(m.IDs, magebloodFlasks) && m.Value != nil {
			return strconv.Itoa(int(*m.Value)) + " Flasks"
		}
	}
	return ""
}

// The levels of these supports set the price, while quality does not.
var specialGems = map[string]bool{"Empower Support": true, "Enlighten Support": true, "Enhance Support": true}

func gemVariant(it item.Item) string {
	level := 1
	if special := specialGems[it.Base]; special || it.GemLevel >= 20 {
		level = max(1, it.GemLevel)
	}
	variant := strconv.Itoa(level)
	if q := it.Quality; q > 0 && !specialGems[it.Base] {
		if q >= 16 && q < 20 { // Up to four Gemcutter's Prisms away.
			q = 20
		}
		variant += "/" + strconv.Itoa(q)
	}
	if it.Corrupted {
		variant += "c"
	}
	return variant
}

type Sample struct {
	Time  time.Time
	Price float64
}

// Quote is an average in Chaos Orbs. History starts with the previous day.
type Quote struct {
	Price   float64
	History []Sample
	Fetched time.Time
}

func validPrice(p float64) bool { return p > 0 && !math.IsInf(p, 0) }

// DisableNinjaCache downloads the overview again for every estimate.
func (c *Client) DisableNinjaCache(disabled bool) {
	c.estimates.mu.Lock()
	defer c.estimates.mu.Unlock()
	c.estimates.disabled = disabled
}

// Price finishes a started download even if the user has moved on to another
// item. The next estimate in the same league can then reuse it.
func (c *Client) Price(ctx context.Context, q Query) (Quote, error) {
	if trade.ValidateLeague(q.League) != nil || q.Kind == "" || q.Name == "" {
		return Quote{}, ErrNoPrice
	}
	n := &c.estimates
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Quote{}, err
	}
	if age := time.Since(n.fetched); n.disabled || n.league != q.League || age < 0 || age >= ninjaTTL {
		lines, err := c.overview(context.WithoutCancel(ctx), q.League)
		if err != nil {
			return Quote{}, err
		}
		n.league, n.fetched, n.lines = q.League, time.Now(), lines
	}
	line, ok := q.match(n.lines[ninjaKey{q.Kind, q.Name}])
	if !ok {
		return Quote{}, ErrNoPrice
	}
	return line.quote(time.Now()), nil
}

func (c *Client) overview(ctx context.Context, league string) (map[ninjaKey][]ninjaLine, error) {
	params := url.Values{"league": {league}, "language": {"en"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ninjaURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var groups map[string]json.RawMessage
	if err := c.do(req, ninja, requestPolicy{throttle: true}, 24<<20, &groups); err != nil {
		return nil, err
	}
	out := make(map[ninjaKey][]ninjaLine)
	for _, raw := range groups {
		var overviews []struct {
			Type  string
			Lines []ninjaLine
		}
		if json.Unmarshal(raw, &overviews) != nil {
			continue
		}
		for _, o := range overviews {
			var kind string
			switch {
			case o.Type == "Map" || o.Type == "BaseType" || o.Type == "Beast" || o.Type == "":
				continue
			case strings.HasPrefix(o.Type, "Unique"):
				kind = kindUnique
			case o.Type == "SkillGem":
				kind = kindGem
			case o.Type == "DivinationCard":
				kind = kindCard
			default:
				kind = kindItem
			}
			for _, line := range o.Lines {
				if validPrice(line.Chaos) {
					key := ninjaKey{kind, line.Name}
					out[key] = append(out[key], line)
				}
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no poe.ninja prices for %s", league)
	}
	return out, nil
}

// The variant of a unique lists its roll, base type and links, in that order.
// Several matching lines mean that the item needs a closer look.
func (q Query) match(lines []ninjaLine) (ninjaLine, bool) {
	var found []ninjaLine
	for _, line := range lines {
		if q.Kind != kindUnique {
			if line.Variant == q.Variant {
				found = append(found, line)
			}
			continue
		}
		links := 0
		var tokens []string
		for token := range strings.SplitSeq(line.Variant, ", ") {
			switch token {
			case "":
			case "5L":
				links = 5
			case "6L":
				links = 6
			default:
				tokens = append(tokens, token)
			}
		}
		if links == q.Links && (q.Base == "" || len(tokens) == 0 || slices.Contains(tokens, q.Base)) &&
			(q.Variant == "" || slices.Contains(tokens, q.Variant)) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		return ninjaLine{}, false
	}
	return found[0], true
}

func (line ninjaLine) quote(now time.Time) Quote {
	q := Quote{Price: line.Chaos, Fetched: now}
	last := len(line.Graph) - 1
	if last < 1 || line.Graph[last] == nil || *line.Graph[last] <= -100 {
		return q
	}
	for i := last - 1; i >= 0; i-- {
		if v := line.Graph[i]; v != nil && *v > -100 {
			q.History = append(q.History, Sample{now.AddDate(0, 0, i-last), line.Chaos * (100 + *v) / (100 + *line.Graph[last])})
		}
	}
	return q
}
