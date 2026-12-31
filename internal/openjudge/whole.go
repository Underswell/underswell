package openjudge

import (
	"slices"
	"strings"

	"underswell/internal/openimage"
	"underswell/internal/openresult"
)

// read says that the named report of this run was read, also where it holds no case.
func (j *Judge) read(c openimage.Counts, cases []openimage.Case) bool {
	return j.c.Report != "" && cases != nil && !c.Elsewhere && !c.Unfit && !c.Untold
}

// noCaseOf says that no case of these has the asked name or could be it, passed, skipped or failed.
func noCaseOf(proven string, cases []openimage.Case, file, name string) bool {
	found, _ := openimage.Matching(cases, file, name)
	return proven == "" && len(found) == 0 && !slices.ContainsFunc(cases, func(c openimage.Case) bool { return strings.HasSuffix(c.Name, " "+name) })
}

func passedCase(c openimage.Case) bool { return !c.Failed && !c.Skipped }

// showWhole keeps what the whole run of the change shows, for a person: where the report of the command for one case
// has no case of the name, and every suite was run and reported with no failure and a pass, and
// no report contradicts itself.
func (j *Judge) showWhole(r *openresult.Result, every []openimage.Case, broke bool) {
	if !j.unshown {
		return // the sentence cannot be said: nothing is counted
	}
	passed := 0
	for _, c := range every {
		if passedCase(c) {
			passed++
		}
	}
	if !broke && r.Proof.Reported == r.Proof.Suites && !r.Proof.Unfit && passed > 0 {
		r.Whole = &openresult.Whole{Cases: passed}
	}
}
