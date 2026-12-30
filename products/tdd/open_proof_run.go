package tdd

import (
	"fmt"

	"underswell/internal/openresult"
)

// runGaps is what one run does not prove of its phase.
func runGaps(o *openresult.Result) (gaps []Gap) {
	if unprepared(o) {
		return []Gap{{"unprepared", "the project could not be set up for a run"}}
	}
	p := o.Proof
	if p.Retried {
		gaps = append(gaps, Gap{"flaky", "a report says that a test was run again"})
	}
	if p.Unfit {
		gaps = append(gaps, Gap{"totals", "a report declares totals that its own cases do not have"})
	}
	unsure := p.Named == "ambiguous"
	if unsure {
		gaps = append(gaps, Gap{"ambiguous", "the case of that name may be another test"})
	}
	if o.Phase == "red" {
		if !unsure && (o.One.Exit == 0 || p.Named != "failed" && !p.NotBuilt) {
			gaps = append(gaps, Gap{"red", "the new test was not seen to fail before the change, nor to be not built"})
		}
		return gaps
	}
	if !unsure && (o.One.Cmd == "" || o.One.Exit != 0 || p.Named != "passed" || o.One.Failed > 0) {
		gaps = append(gaps, Gap{"green", "the new test was not seen to pass with the change"})
	}
	for _, g := range wholeGaps(o) {
		gaps = addGap(gaps, g)
	}
	return gaps
}

// wholeRun is what both runs of a green must share: the commands in their order and what each suite counted.
func wholeRun(o *openresult.Result) string {
	said := fmt.Sprint(o.Proof.Suites, o.Proof.Checks, o.Proof.Left, o.Proof.LeftChecks)
	for i, r := range o.All {
		if said += fmt.Sprintf(" %q", r.Cmd); i < o.Proof.Suites {
			said += fmt.Sprint(" ", r.Passed)
		}
	}
	return said
}
