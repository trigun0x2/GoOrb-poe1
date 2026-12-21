package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestSamples(t *testing.T) {
	for _, tc := range []struct{ condition, text, format, want string }{
		{"1|#", "{0:+d} to maximum Life", "", "+1 to maximum Life"},
		{"#|-1", "{0}% reduced", "negate 1 canonical_line", "4% reduced"},
		{"0", "{0:d}", "", "0"},
		{"6|#", "{0}", "", ""},
		{"#", "{0}", "unknown 1", ""},
		{"#", "{1}", "", ""},
	} {
		d := []string{"", "", "", "", "", tc.condition, tc.text, tc.format}
		got, reason := sample(d, []span{{-4, 5}})
		if got != tc.want || (reason == "") != (got != "") {
			t.Errorf("%+v got %q (%s)", tc, got, reason)
		}
	}
}

func TestKnownLifeFilters(t *testing.T) {
	for lang, text := range map[string]string{"en": "+94 to maximum Life", "ru": "+94 к максимуму здоровья"} {
		it, reason := probe("explicit", text, lang)
		if reason != "" {
			t.Fatal(reason)
		}
		if it.Mods[0].Value == nil || *it.Mods[0].Value != 94 {
			t.Fatal("missing numeric roll")
		}
		if err := checkFilter(it, []string{"explicit.stat_3299347043"}); err != "" {
			t.Error(err)
		}
		if err := checkFilter(it, []string{"explicit.stat_0"}); err == "" {
			t.Error("wrong ID passed")
		}
	}
}

func TestAuditSeparatesGaps(t *testing.T) {
	a := newAudit()
	c := map[string]table{
		"stats":  {{"hp", "false", "false"}, {"other", "false", "false"}, {"hidden", "false", "false"}},
		"mods":   {{"m", "", "", "PREFIX", "ITEM"}},
		"ranges": {{"m", "1", "hp", "90", "99"}, {"m", "2", "other", "90", "99"}, {"m", "3", "hidden", "1", "2"}},
		"descriptions": {
			{"csd", "1", "hp", "en", "1", "#", "{0:+d} to maximum Life", ""},
			{"csd", "2", "other", "en", "1", "#", "{0:+d} to maximum Life", ""},
			{"csd", "3", "hp", "ru", "1", "#", "{0} unknown test stat", ""},
			{"csd", "4", "other", "ru", "1", "#", "{0}", "unknown 1"},
		},
	}
	if err := a.stats(c); err != nil {
		t.Fatal(err)
	}
	if a.counts["CSD sample total"] != [2]int{2, 3} {
		t.Fatal(a.counts)
	}
	if a.counts["CSD retained in parsed item"] != [2]int{3, 3} {
		t.Fatal(a.counts)
	}
	for report, n := range map[string]int{"ambiguous-stats": 1, "missing-stats": 2, "missing-trade-ids": 1, "unverified-stats": 1, "invalid-filters": 0} {
		if got := len(a.reports[report]) - 1; got != n {
			t.Errorf("%s: %d want %d", report, got, n)
		}
	}
	if !a.lost(item.Item{}, "test", "hp", "en", "explicit", "+94 to maximum Life", "dropped") {
		t.Error("expected direct match")
	}
	dir := t.TempDir()
	if err := a.write(dir); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "missing-trade-ids.tsv"))
	if err != nil || !strings.Contains(string(b), "unknown test stat") {
		t.Fatalf("missing example: %s %v", b, err)
	}
}

func TestRejectPartialSnapshot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCatalog(dir); err == nil {
		t.Fatal("accepted incomplete snapshot")
	}
}
