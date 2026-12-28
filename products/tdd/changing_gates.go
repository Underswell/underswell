package tdd

import (
	"fmt"
	"slices"
	"strings"
)

// changingProblems adds what a pytest case that one run alone has may not be: a case of a test that did not pass in
// both runs, or that is required, baseline or recorded by an earlier phase without cases; a case that is itself
// required, baseline or recorded earlier. It returns the note of the cases that do change, "" for none. Runs that
// differ in another way, as those of another language do, add nothing here: the agreement refuses them.
func changingProblems(s PhaseSet, ps *problems) string {
	if s.Rerun == nil {
		return ""
	}
	command, recorded, rerun := s.Phase.Result.Command, s.Phase.Result.Passed, s.Rerun.Result.Passed
	names, _ := changing(command, recorded, rerun)
	if len(names) == 0 {
		return ""
	}
	if bad := unpassedTest(command, names, recorded); bad != "" {
		ps.add("passed names: %s", bad)
	}
	in := s.Phase.Input
	named := map[string]bool{in.RequiredTest: true}
	for _, b := range in.BaselineTests {
		named[b] = true
	}
	earlier := map[string]Phase{}
	for _, p := range s.Predecessors {
		for _, name := range slices.Concat(p.Result.Passed, p.Result.Failed, p.Result.Skipped) {
			earlier[name] = p.phase()
		}
	}
	for _, name := range names {
		test, _ := pytestCaseOf(command, name)
		if named[name] {
			ps.add("test %s passed in one of the two runs only", name)
		}
		if named[test] {
			ps.add("test %s is required or baseline, and its case %s ran in one of the two runs only", test, name)
		}
		if phase, ok := earlier[name]; ok {
			ps.add("case %s of phase %s ran in one of the two runs only", name, phase)
		}
		cases := func(n string) bool { return strings.HasPrefix(n, test+"/") }
		for _, p := range s.Predecessors {
			all := slices.Concat(p.Result.Passed, p.Result.Failed, p.Result.Skipped)
			if slices.Contains(all, test) && !slices.ContainsFunc(all, cases) {
				ps.add("test %s ran without cases in phase %s, and its case %s ran in one of the two runs only", test, p.phase(), name)
			}
		}
	}
	return fmt.Sprintf("; %d case names change from run to run, such as %s", len(names)/2, names[0])
}
