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

// Trade skill IDs use a separate namespace. Homonyms share a count filter.
//
//go:embed skills.tsv
var skillTemplates string

//go:embed jewel-options.tsv
var jewelOptions string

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
	if m.Kind == "explicit" || len(m.IDs) != 1 || m.CandidateID != "" || len(m.Parts) != 0 {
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

func (it Item) Variant(m Mod) bool {
	if it.Rarity != "Unique" || (m.Kind != "explicit" && m.Kind != "desecrated") || len(m.IDs) == 0 {
		return false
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
		if len(match.ids) != 1 || strings.Contains(match.flags, ":") {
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
	loadStats(jewelOptions)
	loadStats(skillTemplates)
	indexLiterals()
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
		// Keystone names can also occur on equipment with a different trade ID.
		if it.Rarity == "Unique" && it.Category() == "Jewel" && m.Kind == "explicit" {
			// Advanced descriptions can include the names of the roll endpoints.
			label := m.Text
			if strings.Contains(label, "(") {
				label = strings.TrimSpace(namedRange.ReplaceAllString(label, ""))
			}
			if exact, ok := stats[number.ReplaceAllString(label, "#")+"\tjewel.explicit"]; ok {
				m.Text = label
				return exact, true
			}
		}
		if it.weapon() {
			if exact, ok := m.lookup(pattern, "weapon."+kind); ok {
				return exact, true
			}
		}
		return m.lookup(pattern, kind)
	}
	match, ok := lookup(m.Kind)
	if !ok && m.Kind == "explicit" {
		if match, ok = stats[pattern+"\tskill"]; ok {
			m.Kind = "skill"
		}
	}
	// Plain copies may omit the Enhancement header. Only an amulet can
	// infer this domain here, since jewels have separate allocation IDs.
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
	if _, parts, ok := strings.Cut(match.flags, ":"); ok {
		m.Parts = strings.Split(parts, ",")
		if len(m.IDs) != 1 || len(m.Parts) != len(m.Rolls) {
			m.IDs, m.Parts = nil, nil
		}
		return
	}
	m.Better = 1
	if strings.HasPrefix(match.flags, "-1") {
		m.Better = -1
	}
	if strings.HasPrefix(match.flags, "0") {
		m.Better = 0
	}
	m.Invert = strings.Contains(match.flags, "i")
	m.Decimal = strings.Contains(match.flags, "d")
	m.AutoSelect = strings.Contains(match.flags, "a")
	m.CharmSlot = strings.Contains(match.flags, "c")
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
	case len(m.Rolls) > 0:
		m.IDs = nil
	}
}
