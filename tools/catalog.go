// Command catalog generates GoOrb's English and Russian lookup tables from EE2.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func read[T any](path string, add func(T)) {
	f, err := os.Open(path)
	check(err)
	defer func() { check(f.Close()) }()
	scan := bufio.NewScanner(f)
	scan.Buffer(nil, 2<<20)
	for scan.Scan() {
		var v T
		check(json.Unmarshal(scan.Bytes(), &v))
		add(v)
	}
	check(scan.Err())
}
func write(name string, lines []string) {
	slices.Sort(lines)
	check(os.WriteFile("internal/item/"+name, []byte(strings.Join(slices.Compact(lines), "\n")+"\n"), 0644))
}

type base struct {
	Name, RefName, Namespace string
	Craftable                struct{ Category string }
	Unique                   struct {
		Base       string
		FixedStats []string
	}
}
type stat struct {
	Stats    []stat
	Resolve  struct{ Test []any }
	Ref      string
	Better   int
	DP       json.RawMessage
	Matchers []struct {
		String string
		Negate bool
		Value  *float64
	}
	Trade struct {
		Inverted bool
		Count    bool
		IDs      map[string][]string
		Option   any
	}
}

func main() {
	if len(os.Args) == 4 && os.Args[1] == "jewels" {
		writeJewelOptions(os.Args[2], os.Args[3])
		return
	}
	if len(os.Args) != 2 {
		panic("usage: go run ./tools <EE2 checkout>")
	}
	dir := filepath.Join(os.Args[1], "renderer", "public", "data")
	var bases, names, mods, variants []string
	explicit := map[string][]string{}
	for _, lang := range []string{"en", "ru"} {
		read(filepath.Join(dir, lang, "stats.ndjson"), func(group stat) {
			entries := group.Stats
			if len(entries) == 0 {
				entries = []stat{group}
			}
			// A resolved group can contain local and global versions of
			// one modifier. Keep its alternatives together, never unrelated rows.
			options := map[string][]string{}
			for index, s := range entries {
				explicit[s.Ref] = s.Trade.IDs["explicit"]
				// Jewel options come from trade's per-option IDs in jewel-options.tsv.
				if s.Trade.Option != nil && !s.Trade.Count {
					continue
				}
				flags := fmt.Sprint(s.Better)
				if len(s.DP) > 0 && string(s.DP) != "false" && string(s.DP) != "0" {
					flags += "d"
				}
				if s.Trade.Inverted {
					flags += "i"
				}
				if strings.Contains(s.Ref, "maximum Life") || strings.Contains(s.Ref, "Resistance") || strings.Contains(s.Ref, "Movement Speed") {
					flags += "a"
				}
				if strings.HasSuffix(s.Ref, " Charm Slot") {
					flags += "c"
				}
				for _, m := range s.Matchers {
					if strings.TrimSpace(m.String) == "" || strings.ContainsAny(m.String, "\r\n\t") {
						continue
					}
					sign := ""
					if m.Negate {
						sign = "-"
					}
					if m.Value != nil {
						sign += fmt.Sprint(*m.Value)
					}
					for k, ids := range s.Trade.IDs {
						if len(ids) == 0 || !slices.Contains([]string{"explicit", "implicit", "fractured", "desecrated", "rune", "enchant", "crafted"}, k) {
							continue
						}
						if s.Trade.Option != nil {
							// Counted options (Mageblood) encode the option in the ID.
							if m.Value == nil || len(ids) != 1 {
								continue
							}
							ids = []string{ids[0] + "|" + fmt.Sprint(*m.Value)}
							sign = ""
						}
						key := strings.TrimSpace(m.String) + "\t" + k + "\t" + sign + "\t" + flags
						options[key] = append(options[key], ids...)
						if index < len(group.Resolve.Test) && group.Resolve.Test[index] == "WEAPON" {
							options[strings.TrimSpace(m.String)+"\tweapon."+k+"\t"+sign+"\t"+flags] = ids
						}
					}
				}
			}
			for key, ids := range options {
				slices.Sort(ids)
				f := strings.Split(key, "\t")
				mods = append(mods, strings.Join([]string{f[0], f[1], f[2], strings.Join(slices.Compact(ids), ","), f[3]}, "\t"))
			}
		})
		read(filepath.Join(dir, lang, "items.ndjson"), func(b base) {
			if b.Name == "" || b.RefName == "" || strings.ContainsAny(b.Name+b.RefName, "\r\n\t") {
				return
			}
			if b.Namespace == "ITEM" {
				bases = append(bases, b.RefName)
			}
			if lang == "ru" {
				names = append(names, strings.TrimRight(strings.Join([]string{b.Namespace, b.Name, b.RefName, b.Craftable.Category}, "\t"), "\t"))
			}
			if lang == "en" && b.Unique.FixedStats != nil {
				fields := []string{b.RefName, b.Unique.Base}
				for _, ref := range b.Unique.FixedStats {
					fields = append(fields, explicit[ref]...)
				}
				variants = append(variants, strings.Join(fields, "\t"))
			}
		})
	}
	write("variants.tsv", variants)
	write("names-ru.tsv", names)
	write("bases.txt", bases)
	write("stats.tsv", mods)
	license, err := os.ReadFile(filepath.Join(os.Args[1], "LICENSE"))
	check(err)
	check(os.WriteFile("internal/item/EE2-LICENSE.txt", license, 0644))
}
