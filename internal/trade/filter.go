package trade

import (
	"math"
	"strconv"
	"strings"
)

type Row struct {
	Label, Source, SourceText string
	Kind                      string
	Section                   int // Zero for calculated filters and equipment fields.
	Pending                   bool
	Tier                      int
	Enabled                   bool
	Min, Max                  string
	value                     *float64
	group, key                string
	ids                       []string
	sources                   []string
	anySource                 bool
	part                      string
	Range                     *[2]float64
	AllowZeroMin              bool
	Better                    int
	Invert, Decimal, Variant  bool
	// Some trade IDs encode a fixed number even though the item has no roll.
	Fixed                    bool
	autoMin, autoMax         string
	perfectOnly, noTolerance bool
	HiddenBy                 HideReason
}

func (r Row) Default(upper bool) string {
	if upper {
		return r.autoMax
	}
	return r.autoMin
}

func (r Row) Available() bool { return r.group != "" || len(r.ids) > 0 }
func (r Row) Numeric() bool   { return r.Available() && r.value != nil }
func (r Row) Local() bool     { return r.part != "" }

// ColumnKey deliberately excludes the translated label, roll and search bounds.
func (r Row) ColumnKey() string {
	if !r.Numeric() {
		return ""
	}
	if r.Local() {
		return r.ids[0] + ":" + r.part
	}
	if r.key != "" {
		return r.key
	}
	return strings.Join(r.ids, ",")
}

func (r Row) RollText(v float64) string {
	s := format(v)
	switch r.ColumnKey() {
	case "quality", "crit", "block", totalFire, totalCold, totalLightning, totalAllRes, increasedES, totalElemental, totalChaos, totalSpeed, "map_iir", "map_packsize", "map_rare_monsters", "map_magic_monsters", "map_bonus":
		return s + "%"
	}
	// Equipment rows can mention estimated DPS at (20%) quality.
	if r.key == "" && strings.Contains(r.Label, "%") {
		return s + "%"
	}
	return s
}

// Original returns the item's roll independently of the edited search bounds.
func (r Row) Original() float64 {
	if r.value == nil {
		return 0
	}
	return math.Round(*r.value*100) / 100
}
func format(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }
