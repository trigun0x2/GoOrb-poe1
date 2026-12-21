// Command jewels updates only the jewel dictionary from two offline Trade snapshots.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

func main() {
	if len(os.Args) != 4 || os.Args[1] != "jewels" {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools jewels en.json ru.json")
		os.Exit(2)
	}
	writeJewelOptions(os.Args[2], os.Args[3])
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

// Read the English and Russian trade2/data/stats snapshots offline. Some
// options are only available on the trade site, including the three Affinities.
func writeJewelOptions(paths ...string) {
	option := regexp.MustCompile(`^explicit\.stat_(1867001943|3850797892|2541588780|2954116742|448592698|2422708892|3642528642|3891355829|3831171903|3418580811)\|[0-9]+$`)
	labels := make(map[string][]string)
	for _, path := range paths {
		var data struct {
			Result []struct{ Entries []struct{ ID, Text string } }
		}
		raw, err := os.ReadFile(path)
		check(err)
		check(json.Unmarshal(raw, &data))
		found := false
		for _, group := range data.Result {
			for _, entry := range group.Entries {
				if !option.MatchString(entry.ID) {
					continue
				}
				found = true
				// Clipboard mods arrive a line at a time. Listings join the lines.
				first, _, _ := strings.Cut(entry.Text, "\n")
				for _, text := range []string{first, entry.Text} {
					label := strings.Join(strings.Fields(text), " ")
					label = strings.ReplaceAll(label, "+#", "#")
					if label == "" {
						panic("empty jewel option " + entry.ID)
					}
					labels[label] = append(labels[label], entry.ID)
				}
			}
		}
		if !found {
			panic("missing jewel options in " + path)
		}
	}
	var rows []string
	for label, ids := range labels {
		slices.Sort(ids)
		rows = append(rows, label+"\tjewel.explicit\t\t"+strings.Join(slices.Compact(ids), ",")+"\t1")
	}
	slices.Sort(rows)
	check(os.WriteFile("internal/item/jewel-options.tsv", []byte(strings.Join(rows, "\n")+"\n"), 0644))
}
