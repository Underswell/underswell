package tdd

import (
	"fmt"
	"strings"
)

// MatchSwiftXUnit requires the report's cases to be exactly the stream's function tests, and its failed cases exactly the tests that
// failed or errored in the stream. The stream classifies; the report only has to agree.
func MatchSwiftXUnit(run SwiftRun, x SwiftXUnit) error {
	want := map[string]bool{}
	for id, o := range SwiftOutcomes(run) {
		if i := strings.LastIndex(id, "/"); i > 0 {
			id = id[:i]
		}
		want[id] = o == "failed" || o == "error"
	}
	if len(want) != len(x.Cases) {
		return fmt.Errorf("the stream has %d tests, the report %d cases", len(want), len(x.Cases))
	}
	for _, c := range x.Cases {
		if failed, ok := want[c]; !ok || failed != x.Failed[c] {
			return fmt.Errorf("case %s differs between the stream and the report", c)
		}
	}
	return nil
}
