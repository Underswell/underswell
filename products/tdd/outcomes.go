package tdd

import "slices"

// contradictory names the tests r reports with two of passed, failed and skipped: two tests under one name, so
// neither outcome can be trusted.
func contradictory(r Payload) []string {
	var out []string
	for _, name := range slices.Concat(r.Passed, r.Failed) {
		both := slices.Contains(r.Passed, name) && slices.Contains(r.Failed, name)
		if (both || slices.Contains(r.Skipped, name)) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// outcomeProblems adds what no phase accepts: a name with two outcomes, and a named test that is skipped.
func outcomeProblems(p PhaseRecord, ps *problems) {
	if two := contradictory(p.Result); len(two) > 0 {
		ps.add("tests with contradictory outcomes %s", skippedList(two))
	}
	for _, t := range append([]string{p.Input.RequiredTest}, p.Input.BaselineTests...) {
		if slices.Contains(p.Result.Skipped, t) {
			ps.add("test %s is skipped", t)
		}
	}
}
