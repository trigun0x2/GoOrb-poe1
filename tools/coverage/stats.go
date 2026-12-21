package main

import (
	"fmt"
	"strconv"
	"strings"
)

type span struct{ lo, hi int }

// Use a real endpoint or an integer inside both the CSD condition and a roll.
// Unhandled CSD directives must never become apparent parser failures.
func sample(d []string, rolls []span) (string, string) {
	if strings.ContainsAny(d[6], "\r\n") || strings.Contains(d[6], `\n`) || d[6] == "" {
		return "", "multiline or empty"
	}
	low, high, interval := strings.Cut(d[5], "|")
	if !interval {
		high = low
	}
	lo, hi := -1<<31, 1<<31-1
	var err error
	if low != "#" {
		lo, err = strconv.Atoi(low)
		if err != nil {
			return "", "condition"
		}
	}
	if high != "#" {
		hi, err = strconv.Atoi(high)
		if err != nil {
			return "", "condition"
		}
	}
	for _, r := range rolls {
		v := max(r.lo, lo)
		if v > min(r.hi, hi) {
			continue
		}
		switch strings.TrimSpace(strings.TrimSuffix(d[7], "canonical_line")) {
		case "":
		case "negate 1":
			v = -v
		default:
			return "", "format"
		}
		text := strings.NewReplacer("{0:+d}", fmt.Sprintf("%+d", v), "{0}", strconv.Itoa(v), "{0:d}", strconv.Itoa(v)).Replace(d[6])
		if strings.ContainsAny(text, "{}") {
			return "", "placeholder"
		}
		return text, ""
	}
	return "", "outside roll range"
}

func (a *audit) stats(c map[string]table) error {
	implicit := map[string]bool{}
	for _, b := range c["bases"] {
		for _, id := range strings.Split(b[7], "|") {
			if id != "" {
				implicit[id] = true
			}
		}
	}
	mods := map[string]string{}
	for _, m := range c["mods"] {
		kind := ""
		if implicit[m[0]] {
			kind = "implicit"
		} else if m[4] == "ITEM" && (m[3] == "PREFIX" || m[3] == "SUFFIX" || m[3] == "UNIQUE") {
			kind = "explicit"
		}
		mods[m[0]] = kind
	}
	weapon := map[string]bool{}
	for _, s := range c["stats"] {
		weapon[s[0]] = s[2] == "true"
	}
	used := map[string]bool{}
	rolls := map[string]map[string][]span{}
	for _, r := range c["ranges"] {
		id := r[2]
		kind, ok := mods[r[0]]
		local, found := weapon[id]
		lo, e1 := strconv.Atoi(r[3])
		hi, e2 := strconv.Atoi(r[4])
		if !ok || !found || e1 != nil || e2 != nil {
			return fmt.Errorf("invalid range or reference: %q", r)
		}
		used[id] = true
		if kind == "" {
			continue
		}
		if local {
			kind = "weapon." + kind
		}
		if rolls[id] == nil {
			rolls[id] = map[string][]span{}
		}
		rolls[id][kind] = append(rolls[id][kind], span{min(lo, hi), max(lo, hi)})
	}
	present := map[string]bool{}
	for _, d := range c["descriptions"] {
		for _, id := range strings.Fields(d[2]) {
			present[d[3]+id] = true
		}
	}
	for _, id := range sortedKeys(used) {
		for _, lang := range []string{"en", "ru"} {
			if !a.check("CSD references "+lang, present[lang+id]) {
				a.add("missing-stats", "ranges", id, lang, "", "", "no CSD reference")
			}
		}
		if rolls[id] == nil {
			a.add("unverified-stats", "ranges", id, "", "", "", "outside selected item domains")
		}
	}
	patterns := map[string]string{}
	for _, d := range c["descriptions"] {
		fields := strings.Fields(d[2])
		if len(fields) != 1 {
			for _, id := range fields {
				if rolls[id] != nil {
					a.add("unverified-stats", d[0], d[2], d[3], d[6], "", "compound description")
					break
				}
			}
			continue
		}
		id, lang := d[2], d[3]
		for _, kind := range sortedKeys(rolls[id]) {
			text, reason := sample(d, rolls[id][kind])
			context := lang + " " + kind
			source := d[0] + "#" + d[1] + "." + d[4]
			if reason != "" {
				a.add("unverified-stats", source, id, context, d[6], "", reason)
				continue
			}
			pattern := context + " " + d[6]
			if other := patterns[pattern]; other != "" && other != id {
				a.add("ambiguous-stats", source, id, context, d[6], "", "same template as "+other)
			} else {
				patterns[pattern] = id
			}
			it, reason := probe(kind, text, lang)
			a.check("CSD retained in parsed item", len(it.Mods) == 1 && it.Mods[0].Text != "")
			a.check("CSD sample total", reason == "")
			if !a.check("CSD sample "+context, reason == "") {
				if !a.lost(it, source, id, context, kind, text, reason) {
					a.add("missing-trade-ids", source, id, context, text, "", reason)
				}
				continue
			}
			ids := it.Mods[0].IDs
			reason = checkFilter(it, ids)
			if !a.check("Resolved CSD -> exact JSON", reason == "") {
				a.add("invalid-filters", source, id, context, text, strings.Join(ids, ","), reason)
			}
		}
	}
	return nil
}
