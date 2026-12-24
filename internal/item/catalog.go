package item

import (
	_ "embed"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Example is the sample item displayed in demo mode.
//
//go:embed example.txt
var Example string

//go:embed bases.txt
var basesEN string

//go:embed stats.tsv
var statTemplates string

// Transfigured gems are listed under the ordinary skill with a discriminator.
//
//go:embed gems.tsv
var gemRows string

//go:embed variants.tsv
var variantRows string

type mapping struct {
	ids   []string
	sign  string
	flags string
}

var bases = make(map[string]bool)
var stats = make(map[string]mapping)

// A translation can be missing for one source. Index the canonical Trade stat
// after item-specific parsing has distinguished local and global modifiers.
var sourcesByStat = make(map[string][]string)

func (m Mod) TradeSources() []string {
	if m.Kind == "explicit" || len(m.IDs) != 1 || m.CandidateID != "" {
		return nil
	}
	stat, ok := strings.CutPrefix(m.IDs[0], m.Kind+".")
	ids := sourcesByStat[stat]
	if !ok || len(ids) < 2 || !slices.Contains(ids, m.IDs[0]) {
		return nil
	}
	// Prefer the item's own roll if several sources match the chosen bounds.
	out := make([]string, 1, len(ids))
	out[0] = m.IDs[0]
	for _, id := range ids {
		if id != out[0] {
			out = append(out, id)
		}
	}
	return out
}

// Numeric literals in "per 100 maximum Life" must match exactly, and
// must not contribute to the roll or its range.
type literalTemplate struct {
	key    string
	tokens []string
}

var templateNumber = regexp.MustCompile(`[+-]?(?:#|[0-9]+(?:\.[0-9]+)?)`)
var literals = make(map[string][]literalTemplate)
var variantIDs = make(map[[3]string]bool)
var transfigured = make(map[string][2]string)

// TradeType returns the searchable base and its optional discriminator.
func (it Item) TradeType() (name, discriminator string) {
	if gem, ok := transfigured[it.Base]; ok {
		return gem[0], gem[1]
	}
	if gem, ok := transfigured[it.VaalOf]; ok {
		return it.Base, gem[1]
	}
	switch it.Base {
	case "Map", "Blighted Map", "Blight-ravaged Map":
		return "Map", "map"
	}
	return it.Base, ""
}

// These uniques draw every other explicit modifier from a pool.
var pooledUniques = map[string]bool{
	"Watcher's Eye": true, "Sublime Vision": true, "Megalomaniac": true, "Precursor's Emblem": true, "The Balance of Terror": true,
	"That Which Was Taken": true, "Impossible Escape": true, "Forbidden Flame": true, "Forbidden Flesh": true,
}

func (it Item) Variant(m Mod) bool {
	if it.Rarity != "Unique" || m.Kind != "explicit" || len(m.IDs) == 0 {
		return false
	}
	if pooledUniques[it.Name] {
		switch m.IDs[0] {
		// Watcher's Eye always has increased maximum Energy Shield, Life and Mana.
		case "explicit.stat_2482852589", "explicit.stat_983749596", "explicit.stat_2748665614":
			return false
		}
		return true
	}
	if it.Category() == "Jewel" && strings.Contains(m.IDs[0], "|") {
		return true
	}
	// A new modifier is not evidence that the item can roll it as a choice.
	for _, id := range m.IDs {
		if variantIDs[[3]string{it.Name, it.Base, id}] {
			return true
		}
	}
	return false
}

func init() {
	for line := range strings.Lines(basesEN) {
		bases[strings.TrimSpace(line)] = true
	}
	loadStats(statTemplates)
	for _, match := range stats {
		if len(match.ids) != 1 {
			continue
		}
		id := match.ids[0]
		_, stat, ok := strings.Cut(id, ".")
		if ok && strings.HasPrefix(stat, "stat_") && !strings.Contains(stat, "|") {
			sourcesByStat[stat] = append(sourcesByStat[stat], id)
		}
	}
	for stat, ids := range sourcesByStat {
		slices.Sort(ids)
		sourcesByStat[stat] = slices.Compact(ids)
	}
	indexLiterals()
	for line := range strings.Lines(gemRows) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		transfigured[f[0]] = [2]string{f[1], f[2]}
	}
	for line := range strings.Lines(variantRows) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) == 3 {
			variantIDs[[3]string{f[0], f[1], f[2]}] = true
		}
	}
}

func loadStats(data string) {
	for line := range strings.Lines(data) {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		key := fields[0] + "\t" + fields[1]
		// Ambiguous translations must never silently select the wrong stat.
		if _, ok := stats[key]; ok {
			stats[key] = mapping{}
			continue
		}
		stats[key] = mapping{strings.Split(fields[3], ","), fields[2], fields[4]}
	}
}

func indexLiterals() {
	for key, match := range stats {
		label, kind, _ := strings.Cut(key, "\t")
		// The numeric parser already retains the minus sign. Some rune
		// templates also spell it out and negate the unsigned capture.
		if strings.HasPrefix(label, "-#") {
			plain := stats[key[1:]]
			if plain.sign == "" && plain.flags == match.flags && slices.Equal(plain.ids, match.ids) {
				continue
			}
		}
		if strings.ContainsAny(label, "0123456789") || strings.Contains(label, "+#") || strings.Contains(label, "-#") {
			shape := templateNumber.ReplaceAllString(label, "#") + "\t" + kind
			literals[shape] = append(literals[shape], literalTemplate{key, templateNumber.FindAllString(label, -1)})
		}
	}
}

func magicBase(name string) string {
	words := strings.Fields(name)
	var best string
	for i := range words {
		for end := i + 1; end <= len(words); end++ {
			candidate := strings.Join(words[i:end], " ")
			if len(candidate) > len(best) && bases[canonicalName(candidate, translated)] {
				best = candidate
			}
		}
	}
	if best == "" {
		return name
	}
	return best
}

func (m *Mod) lookup(pattern, kind string) (mapping, bool) {
	key := pattern + "\t" + kind
	candidates := literals[key]
	if len(candidates) > 0 {
		values := number.FindAllString(m.Text, -1)
		var found *literalTemplate
	next:
		for i, t := range candidates {
			if len(t.tokens) != len(values) || len(values) != len(m.Rolls) {
				continue
			}
			for j, token := range t.tokens {
				switch token {
				case "#":
				case "+#", "-#":
					if token[0] != values[j][0] {
						continue next
					}
				default:
					if token != values[j] || m.Rolls[j].Range != nil {
						continue next
					}
				}
			}
			if found != nil {
				return mapping{}, true
			}
			found = &candidates[i]
		}
		if found != nil {
			rolls := m.Rolls[:0]
			for j, token := range found.tokens {
				if strings.HasSuffix(token, "#") {
					rolls = append(rolls, m.Rolls[j])
				}
			}
			m.Rolls = rolls
			return stats[found.key], true
		}
	}
	match, ok := stats[key]
	return match, ok
}

// Resolve only unambiguous templates. A two-endpoint damage roll uses its mean.
func (m *Mod) resolve(it *Item) {
	pattern := number.ReplaceAllString(m.Text, "#")
	// Localised descriptions sometimes leave two spaces around an empty tag.
	if strings.Contains(pattern, "  ") {
		pattern = strings.Join(strings.Fields(pattern), " ")
	}
	lookup := func(kind string) (mapping, bool) {
		if scope := it.localScope(); scope != "" {
			if exact, ok := m.lookup(pattern, scope+kind); ok {
				return exact, true
			}
		}
		return m.lookup(pattern, kind)
	}
	match, ok := lookup(m.Kind)
	// Listings may omit the source of an anointment.
	if !ok && m.Kind == "explicit" && (it.Class == "Amulets" || it.Category() == "Amulet") &&
		(strings.HasPrefix(pattern, "Allocates ") || strings.HasPrefix(pattern, "Активирует ")) {
		if match, ok = lookup("enchant"); ok {
			m.Kind = "enchant"
		}
	}
	if !ok {
		match, ok = m.lookupCandidate(pattern)
	}
	if !ok || len(match.ids) == 0 {
		return
	}
	m.IDs = match.ids
	m.Better = 1
	if strings.HasPrefix(match.flags, "-1") {
		m.Better = -1
	}
	if strings.HasPrefix(match.flags, "0") {
		m.Better = 0
	}
	m.Invert = strings.Contains(match.flags, "i")
	m.Decimal = strings.Contains(match.flags, "d")
	for _, roll := range m.Rolls {
		if roll.Value != float64(int64(roll.Value)) {
			m.Decimal = true
		}
	}
	switch {
	case match.sign != "" && match.sign != "-":
		v, err := strconv.ParseFloat(match.sign, 64)
		if err == nil {
			m.Value = &v
		}
	case len(m.Rolls) == 1 || (len(m.Rolls) == 2 && (strings.Contains(pattern, "# to #") || strings.Contains(pattern, "# до #") ||
		strings.Contains(pattern, "#% to #%") || strings.Contains(pattern, "#% до #%") || strings.Contains(pattern, "#% - #%"))):
		v := m.Rolls[0].Value
		if len(m.Rolls) == 2 {
			v = (v + m.Rolls[1].Value) / 2
		}
		if match.sign == "-" {
			m.Invert = !m.Invert
			m.Better = -m.Better
		}
		m.Value = &v
	}
	// Several independent rolls have no single number. Search for the modifier itself.
}
