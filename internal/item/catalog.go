package item

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
)

// Example is the sample item displayed in demo mode.
//
//go:embed example.txt
var Example string

//go:embed EE2-LICENSE.txt
var License string

//go:embed bases.txt
var basesEN string

//go:embed stats.tsv
var statTemplates string

//go:embed jewel-options.tsv
var jewelOptions string

//go:embed variants.tsv
var variantsEN string

type mapping struct {
	ids   []string
	sign  string
	flags string
}

var bases = make(map[string]bool)
var stats = make(map[string]mapping)
var fixedStats = make(map[[2]string][]string)

func (it Item) Variant(m Mod) bool {
	if it.Rarity != "Unique" || m.Kind != "explicit" || len(m.IDs) == 0 {
		return false
	}
	if it.Category() == "Jewel" && strings.Contains(m.IDs[0], "|") {
		return true
	}
	ids, ok := fixedStats[[2]string{it.Name, it.Base}]
	return ok && !slices.Contains(ids, m.IDs[0])
}

func init() {
	for line := range strings.Lines(basesEN) {
		bases[strings.TrimSpace(line)] = true
	}
	loadStats(statTemplates)
	loadStats(jewelOptions)
	for line := range strings.Lines(variantsEN) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		fixedStats[[2]string{f[0], f[1]}] = f[2:]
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

// Resolve only unambiguous templates. A two-endpoint damage roll uses its mean.
func (m *Mod) resolve(it *Item) {
	pattern := number.ReplaceAllString(m.Text, "#")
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
			if exact, ok := stats[pattern+"\tweapon."+kind]; ok {
				return exact, true
			}
		}
		if match, ok := stats[pattern+"\t"+kind]; ok {
			return match, true
		}
		match, ok := stats[m.Text+"\t"+kind]
		return match, ok
	}
	match, ok := lookup(m.Kind)
	if !ok && m.Kind == "crafted" {
		match, ok = lookup("explicit")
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
	case len(m.Rolls) == 1 || (len(m.Rolls) == 2 && (strings.Contains(pattern, "# to #") || strings.Contains(pattern, "# до #"))):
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
