package tdd

import (
	"encoding/json"
	"fmt"

	"underswell/internal/openresult"
)

// Runs are the two stored results of one phase: the attempt's own, and the verifier's second run from its verdict.
type Runs struct{ First, Second json.RawMessage }

// Missing says what is not proved of a task: red in its first phase, green and the whole run in its last one, each in
// both runs. Empty: all is proved. It only tells: no gate and no verdict reads it.
func Missing(first, last Runs) (gaps []Gap) {
	var read []Payload
	for _, run := range []struct {
		raw   json.RawMessage
		phase string
	}{{first.First, "red"}, {first.Second, "red"}, {last.First, "green"}, {last.Second, "green"}} {
		p, err := decodeOpen(run.raw)
		if err != nil || p.Open == nil || p.Open.Proof == nil || p.Open.Phase != run.phase {
			gaps = addGap(gaps, Gap{"unknown", fmt.Sprintf("it is not known what a %s run proved", run.phase)})
			continue
		}
		read = append(read, p)
		for _, g := range runGaps(p.Open) {
			gaps = addGap(gaps, g)
		}
	}
	commits := map[string]string{}
	for _, p := range read {
		if c, seen := commits[p.Open.Phase]; seen && c != p.Commit || p.Open.Test != read[0].Open.Test {
			return addGap(gaps, Gap{"other-run", "the stored runs are not of the same test and commit"})
		}
		commits[p.Open.Phase] = p.Commit
	}
	if len(read) == 4 {
		for i, p := range read[:2] {
			red, now := p.Open, read[i+2].Open
			if !red.Proof.NotBuilt && red.One.Counted && now.One.Counted && held(now.One) < held(red.One) {
				gaps = addGap(gaps, Gap{"green", "the new test ran in fewer cases with the change than before it"})
			}
		}
	}
	// Two runs that each prove it all must also have run the same whole suite.
	if n := len(read); len(gaps) == 0 && wholeRun(read[n-2].Open) != wholeRun(read[n-1].Open) {
		gaps = addGap(gaps, Gap{"other-run", "the two runs did not run the same whole suite with the same count"})
	}
	return gaps
}

// held is how many cases a counted run reported.
func held(r openresult.Run) int { return r.Passed + r.Failed + r.Skipped }
