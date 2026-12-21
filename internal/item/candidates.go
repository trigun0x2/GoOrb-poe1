package item

import (
	_ "embed"
	"strings"
	"sync/atomic"
)

//go:embed stat-candidates.tsv
var candidateData string

var candidateNumbers = func() map[string]string {
	numbers := make(map[string]string)
	for line := range strings.Lines(candidateData) {
		label, n, _ := strings.Cut(strings.TrimSpace(line), "\t")
		numbers[label] = n
	}
	return numbers
}()

// The active snapshot is immutable. A refresh only affects future lookups,
// never rows already selected by the user or a pinned search.
var confirmed atomic.Pointer[map[string]int]

// SetTradeStats publishes a complete snapshot of filter IDs and roll counts.
// The caller must not modify the map after handing it off.
func SetTradeStats(arity map[string]int) {
	confirmed.Store(&arity)
}

func (m *Mod) lookupCandidate(pattern string) (mapping, bool) {
	n := candidateNumbers[pattern]
	if n == "" || m.Kind == "" || len(m.Rolls) > 1 {
		return mapping{}, false
	}
	m.CandidateID = m.Kind + ".stat_" + n
	if snapshot := confirmed.Load(); snapshot != nil {
		if count, ok := (*snapshot)[m.CandidateID]; ok && count == len(m.Rolls) {
			// Direction and automatic thresholds are unknown. Use exact rolls.
			return mapping{ids: []string{m.CandidateID}, flags: "0"}, true
		}
	}
	return mapping{}, false
}
