package tdd

import (
	"fmt"
	"slices"
	"strings"

	"underswell/internal/openresult"
)

// Gap is one thing of red, green and the whole run that is not proved. Code is all that a turn may get; Text is for
// the page only, for it may name files and commands of the project.
type Gap struct{ Code, Text string }

func addGap(gaps []Gap, g Gap) []Gap {
	if slices.Contains(gaps, g) {
		return gaps
	}
	return append(gaps, g)
}

// wholeGaps is what the whole run of a green result does not prove.
func wholeGaps(o *openresult.Result) (gaps []Gap) {
	add := func(code, format string, args ...any) { gaps = addGap(gaps, Gap{code, fmt.Sprintf(format, args...)}) }
	p := o.Proof
	if p.Suites < 1 {
		add("no-suite", "no command runs the whole test suite")
	}
	ran := p.Suites - (p.Left - p.LeftChecks) // the suites that were run stand first
	if p.Left > 0 {
		add("left-out", "%d commands of the whole run were not run: %s", p.Left, strings.Join(o.Notes, "; "))
	}
	if len(o.All) != p.Suites+p.Checks-p.Left {
		add("unknown", "the whole run's results are not all there")
	}
	for i, r := range o.All {
		suite := ran == p.Suites && i < p.Suites // with a suite left out, the places say nothing: it asks already
		switch {
		case r.Exit != 0:
			add("failed", "`%s` ended with status %d", r.Cmd, r.Exit)
		case suite && r.Failed > 0:
			add("failed", "`%s`: %d tests failed", r.Cmd, r.Failed)
		case suite && (!r.Counted || r.Passed == 0):
			add("no-count", "`%s` shows no count of tests that passed", r.Cmd)
		}
	}
	counted := slices.ContainsFunc(gaps, func(g Gap) bool { return g.Code == "no-count" })
	if !counted && p.Reported < ran {
		add("no-count", "a count is not from a report of this run")
	}
	for _, l := range []struct {
		code, said string
		names      []string
	}{{"before", "failed before the change too", o.Before}, {"flaky", "failed only once", o.Flaky}, {"broken", "fails now", o.Broken}} {
		if len(l.names) > 0 {
			add(l.code, "%s: %s", l.said, strings.Join(l.names, ", "))
		}
	}
	return gaps
}
