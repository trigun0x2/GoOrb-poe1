// Command dictionaries rebuilds the embedded Path of Exile 1 dictionaries from
// local snapshots. It never contacts the network. See docs/development.md.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type entry struct {
	Name, RefName, Namespace, TradeTag, TradeDisc string
	Exchangeable                                  bool
	Craftable                                     struct{ Category string }
	Unique                                        struct{ Base string }
	Gem                                           struct {
		Transfigured  bool
		NormalVariant string
	}
}

type stat struct {
	Ref      string
	Better   int
	DP       bool
	Matchers []struct {
		String string
		Negate bool
		Value  *float64
	}
	Trade struct {
		Inverted bool
		Option   bool
		IDs      map[string][]string
	}
	Anointments []struct{ Oils string }
	Resolve     *struct {
		Strat string
		Test  []string
	}
	Stats []stat
}

func readLines[T any](path string) []T {
	f, err := os.Open(path)
	check(err)
	defer func() { _ = f.Close() }()
	var out []T
	s := bufio.NewScanner(f)
	s.Buffer(nil, 4<<20)
	for s.Scan() {
		if strings.TrimSpace(s.Text()) == "" {
			continue
		}
		var v T
		check(json.Unmarshal(s.Bytes(), &v))
		out = append(out, v)
	}
	check(s.Err())
	return out
}

func write(path string, lines []string) {
	slices.Sort(lines)
	lines = slices.Compact(lines)
	check(os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644))
	fmt.Println(filepath.Base(path), len(lines))
}

// Only these sources can be requested for ordinary items.
var kinds = []string{"explicit", "implicit", "fractured", "crafted", "enchant", "veiled"}

// A select group stores a separate ID for the modifier on this item type.
var scopes = map[string]string{"WEAPON": "weapon.", "ARMOUR": "armour.", "HEIST_EQUIPMENT": "heist.", "Tincture": "tincture.", "Sanctum Relic": "relic.", "Idol": "idol."}

type match struct {
	sign, flags string
	ids         []string
}

var number = regexp.MustCompile(`[+-]?[0-9]+(?:\.[0-9]+)?`)

type dictionary map[string]match

func (d dictionary) add(scope string, s stat) {
	if s.Trade.Option {
		return // Temple rooms and other pseudo options.
	}
	for _, m := range s.Matchers {
		label := strings.Join(strings.Fields(m.String), " ")
		sign := ""
		switch {
		case m.Value != nil:
			sign = strconv.FormatFloat(*m.Value, 'f', -1, 64)
		case m.Negate:
			sign = "-"
		}
		flags := strconv.Itoa(s.Better)
		if s.DP {
			flags += "d"
		}
		if s.Trade.Inverted {
			flags += "i"
		}
		for _, kind := range kinds {
			ids := s.Trade.IDs[kind]
			if len(ids) == 0 {
				continue
			}
			key := label + "\t" + scope + kind
			next := match{sign, flags, slices.Clone(ids)}
			old, ok := d[key]
			if !ok {
				d[key] = next
				continue
			}
			if len(old.ids) == 0 {
				continue
			}
			if old.sign != sign || old.flags != flags {
				if strings.Contains(label, "#") {
					// A rolled modifier with contradictory directions cannot be searched safely.
					fmt.Fprintln(os.Stderr, "ambiguous, skipped:", key, old, next)
					d[key] = match{}
					continue
				}
				// A flag and a 100% chance share one text. Search for either, without a number.
				old.sign, old.flags = "", "0"
			}
			for _, id := range ids {
				if !slices.Contains(old.ids, id) {
					old.ids = append(old.ids, id)
				}
			}
			slices.Sort(old.ids)
			d[key] = old
		}
	}
}

func (d dictionary) load(stats []stat) {
	for _, s := range stats {
		if s.Resolve == nil {
			d.add("", s)
			continue
		}
		for i, v := range s.Stats {
			scope := ""
			if s.Resolve.Strat == "select" && s.Resolve.Test[i] != "" {
				var ok bool
				if scope, ok = scopes[s.Resolve.Test[i]]; !ok {
					check(fmt.Errorf("unknown scope %q", s.Resolve.Test[i]))
				}
			}
			d.add(scope, v)
		}
	}
}

func category(e entry) string {
	switch c := e.Craftable.Category; c {
	case "":
		if e.Exchangeable || e.TradeTag != "" {
			return "Currency"
		}
		return "Misc"
	case "Body Armour":
		return c
	case "Sanctum Relic":
		return "Relic"
	default:
		if strings.Contains(c, "-Handed ") {
			return strings.Replace(c, "-Handed ", " Hand ", 1)
		}
		return strings.ReplaceAll(c, " ", "")
	}
}

func scopeOf(category string) string {
	switch category {
	case "Body Armour", "Boots", "Gloves", "Helmet", "Shield":
		return "armour."
	case "Bow", "Claw", "Dagger", "RuneDagger", "Sceptre", "Staff", "Warstaff", "Wand", "FishingRod":
		return "weapon."
	}
	if strings.Contains(category, " Hand ") {
		return "weapon."
	}
	return ""
}

var tags = regexp.MustCompile(`\{[^}]*\}`)
var variantTag = regexp.MustCompile(`\{variant:([0-9,]+)\}`)
var rollRange = regexp.MustCompile(`\([+-]?[0-9.]+-[+-]?[0-9.]+\)`)

// Unique choices come from Path of Building. Historic versions of the same
// fixed modifier are not a choice, so only alternatives that still drop count.
func (d dictionary) variants(dir string, categories map[string]string) []string {
	files, err := filepath.Glob(filepath.Join(dir, "*.lua"))
	check(err)
	var out []string
	for _, path := range files {
		data, err := os.ReadFile(path)
		check(err)
		for _, block := range strings.Split(string(data), "[[")[1:] {
			block, _, _ = strings.Cut(block, "]]")
			lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(block, "\r", "")), "\n")
			if len(lines) < 3 || categories[lines[1]] == "" {
				continue
			}
			current := map[string]bool{}
			count := 0
			for _, line := range lines {
				if name, ok := strings.CutPrefix(line, "Variant: "); ok {
					count++
					if !strings.HasPrefix(name, "Pre ") && !strings.Contains(name, "Legacy") {
						current[strconv.Itoa(count)] = true
					}
				}
			}
			if len(current) < 2 {
				continue
			}
			for _, line := range lines {
				tag := variantTag.FindStringSubmatch(line)
				if tag == nil {
					continue
				}
				n := 0
				for id := range strings.SplitSeq(tag[1], ",") {
					if current[id] {
						n++
					}
				}
				if n == 0 || n == len(current) {
					continue
				}
				text := number.ReplaceAllString(rollRange.ReplaceAllString(tags.ReplaceAllString(line, ""), "#"), "#")
				text = strings.ReplaceAll(text, "+#", "#")
				m, ok := d[text+"\t"+scopeOf(categories[lines[1]])+"explicit"]
				if !ok {
					m = d[text+"\texplicit"]
				}
				for _, id := range m.ids {
					out = append(out, lines[0]+"\t"+lines[1]+"\t"+id)
				}
			}
		}
	}
	return out
}

func main() {
	apt := flag.String("apt", "", "Awakened PoE Trade renderer/public/data directory")
	pob := flag.String("pob", "", "Path of Building src/Data/Uniques directory")
	repoe := flag.String("repoe", "", "comma-separated RePoE base_items.json snapshots, newest first")
	flag.Parse()
	if *apt == "" || *pob == "" || *repoe == "" {
		flag.Usage()
		os.Exit(2)
	}
	itemDir := filepath.Join("internal", "item")

	stats := dictionary{}
	english := readLines[stat](filepath.Join(*apt, "en", "stats.ndjson"))
	stats.load(english)
	choices := maps.Clone(stats)
	// Languages stay in separate tables until here, so a shared text cannot hide a conflict.
	russian := dictionary{}
	russian.load(readLines[stat](filepath.Join(*apt, "ru", "stats.ndjson")))
	for key, m := range russian {
		if _, ok := stats[key]; !ok {
			stats[key] = m
		}
	}
	var lines []string
	candidates := map[string]string{}
	for key, m := range stats {
		if len(m.ids) == 0 {
			continue
		}
		label, kind, _ := strings.Cut(key, "\t")
		lines = append(lines, strings.Join([]string{label, kind, m.sign, strings.Join(m.ids, ","), m.flags}, "\t"))
		if strings.Contains(kind, ".") || kind == "veiled" {
			continue
		}
		_, id, ok := strings.Cut(m.ids[0], ".stat_")
		if !ok || len(m.ids) != 1 || m.sign != "" || strings.ContainsAny(m.flags, "i") || strings.Contains(id, "|") || number.MatchString(label) {
			id = ""
		}
		if old, seen := candidates[label]; seen && old != id {
			id = ""
		}
		candidates[label] = id
	}
	write(filepath.Join(itemDir, "stats.tsv"), lines)
	lines = nil
	for label, id := range candidates {
		// Local and global homonyms need the item type, which a candidate does not have.
		_, weapon := stats[label+"\tweapon.explicit"]
		_, armour := stats[label+"\tarmour.explicit"]
		if id != "" && !weapon && !armour {
			lines = append(lines, label+"\t"+id)
		}
	}
	write(filepath.Join(itemDir, "stat-candidates.tsv"), lines)

	// Oils are numbered from Clear (0) to Prismatic (13). Opalescent and
	// above make an anointment worth searching for.
	var ordinary []string
	for _, s := range english {
		for _, id := range s.Trade.IDs["enchant"] {
			option, ok := strings.CutPrefix(id, "enchant.stat_2954116742|")
			if !ok || len(s.Anointments) == 0 {
				continue
			}
			cheap := true
			for oil := range strings.SplitSeq(s.Anointments[0].Oils, ",") {
				n, err := strconv.Atoi(oil)
				check(err)
				cheap = cheap && n < 10
			}
			if cheap {
				ordinary = append(ordinary, option)
			}
		}
	}
	write(filepath.Join("internal", "trade", "ordinary_anoints.txt"), ordinary)

	itemsEN := readLines[entry](filepath.Join(*apt, "en", "items.ndjson"))
	itemsRU := readLines[entry](filepath.Join(*apt, "ru", "items.ndjson"))
	if len(itemsEN) != len(itemsRU) {
		check(fmt.Errorf("item snapshots differ"))
	}
	var bases, names, gems []string
	categories := map[string]string{}
	exchange := map[string]string{}
	for i, e := range itemsEN {
		if e.RefName != itemsRU[i].RefName {
			check(fmt.Errorf("item order differs at %s", e.RefName))
		}
		ru := strings.TrimSpace(itemsRU[i].Name)
		switch e.Namespace {
		case "ITEM":
			bases = append(bases, e.RefName)
			categories[e.RefName] = category(e)
			names = append(names, strings.Join([]string{"ITEM", ru, e.RefName, category(e)}, "\t"))
		case "GEM":
			bases = append(bases, e.RefName)
			names = append(names, strings.Join([]string{"GEM", ru, e.RefName}, "\t"))
			if e.Gem.Transfigured {
				gems = append(gems, strings.Join([]string{e.RefName, e.Gem.NormalVariant, e.TradeDisc}, "\t"))
			}
		case "UNIQUE":
			names = append(names, strings.Join([]string{"UNIQUE", ru, e.RefName}, "\t"))
		case "DIVINATION_CARD":
			names = append(names, strings.Join([]string{"CARD", ru, e.RefName}, "\t"))
		default:
			continue
		}
		if e.Exchangeable || e.TradeTag != "" {
			exchange[e.RefName] = "\t" + e.TradeTag
		}
	}
	write(filepath.Join(itemDir, "bases.txt"), bases)
	write(filepath.Join(itemDir, "names-ru.tsv"), names)
	write(filepath.Join(itemDir, "gems.tsv"), gems)
	write(filepath.Join(itemDir, "variants.tsv"), choices.variants(*pob, categories))

	metadata := map[string]string{}
	for path := range strings.SplitSeq(*repoe, ",") {
		var data map[string]struct{ Name string }
		raw, err := os.ReadFile(path)
		check(err)
		check(json.Unmarshal(raw, &data))
		for _, id := range slices.Sorted(maps.Keys(data)) {
			name := data[id].Name
			// The tradeable stack replaced a socketable or fragment item with the same name.
			better := strings.Contains(id, "/DelveStackable") || strings.Contains(id, "/MapFragments/") && strings.Contains(id, "/Currency")
			if strings.Contains(id, "/Tencent") {
				continue
			}
			if metadata[name] == "" || better {
				metadata[name] = id
			}
		}
	}
	lines = nil
	for name, tag := range exchange {
		lines = append(lines, name+"\t"+metadata[name]+tag)
	}
	write(filepath.Join("internal", "market", "exchange.tsv"), lines)
}
