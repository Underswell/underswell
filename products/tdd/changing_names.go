package tdd

import "slices"

// changing compares the passed names of two runs of one commit that command made. names are those of one run only,
// sorted, when no name stands twice in a run, each of them is a pytest case and every test has as many of them in one
// run as in the other; else why says what differs.
func changing(command, recorded, rerun []string) (names []string, why string) {
	runs := [][]string{recorded, rerun}
	sets := []map[string]bool{{}, {}}
	for side, run := range runs {
		for _, name := range run {
			if sets[side][name] {
				return nil, "test " + name + " is named twice in one run"
			}
			sets[side][name] = true
		}
	}
	count := map[string]int{}
	for side, run := range runs {
		for _, name := range run {
			if sets[1-side][name] {
				continue
			}
			if !pytestCommand(command) {
				return nil, "test " + name + " passed in one of the two runs only; names that change from run to run are accepted for Python (pytest) cases only"
			}
			test, ok := pytestCaseOf(command, name)
			if !ok {
				return nil, "test " + name + " passed in one of the two runs only, and it is no pytest case"
			}
			count[test] += 1 - 2*side
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if test, _ := pytestCaseOf(command, name); count[test] != 0 {
			return nil, "test " + test + " has another number of cases in each of the two runs"
		}
	}
	return names, ""
}

// unpassedTest says which case among names belongs to a test that did not pass, "" for none. It reads one run: a test
// passed in one run alone is among names, and changing has refused it as no case.
func unpassedTest(command, names, recorded []string) string {
	for _, name := range names {
		if test, _ := pytestCaseOf(command, name); !slices.Contains(recorded, test) {
			return "the test " + test + " of case " + name + " did not pass in both runs"
		}
	}
	return ""
}
