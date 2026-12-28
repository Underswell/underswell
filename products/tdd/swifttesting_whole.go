package tdd

import "fmt"

// The checks of a whole run. The stream ends with a line feed; runStarted is the first event and runEnded the last,
// each once; test records come before the first event; no test is parameterized; each test id is declared once; each
// function test is started and ended once, or skipped; and the exit status agrees with the outcomes: 0 with no failed
// test, 1 with one.
func CheckSwiftWhole(raw []byte, run SwiftRun, exit int) error {
	n := len(run.Events)
	switch {
	case len(raw) == 0 || raw[len(raw)-1] != 10:
		return fmt.Errorf("the stream does not end with a line feed")
	case n < 2 || run.Events[0].Kind != "runStarted" || run.Events[n-1].Kind != "runEnded":
		return fmt.Errorf("the stream is not runStarted first and runEnded last")
	case run.Late:
		return fmt.Errorf("a test record follows an event")
	}
	state, declared := map[string]int{}, map[string]bool{}
	for _, t := range run.Tests {
		if declared[t.ID] || t.Parameterized {
			return fmt.Errorf("test %s is declared twice or is parameterized", t.ID)
		}
		declared[t.ID] = true
	}
	skipped := map[string]bool{}
	for i, e := range run.Events {
		switch {
		case (e.Kind == "runStarted" && i != 0) || (e.Kind == "runEnded" && i != n-1):
			return fmt.Errorf("%s in the middle of the run", e.Kind)
		case e.Kind != "runStarted" && e.Kind != "runEnded" && !declared[e.TestID]:
			return fmt.Errorf("%s names the undeclared test %q", e.Kind, e.TestID)
		case e.Kind == "testStarted" && state[e.TestID] == 0, e.Kind == "testEnded" && state[e.TestID] == 1:
			state[e.TestID]++
		case e.Kind == "testStarted" || e.Kind == "testEnded":
			return fmt.Errorf("%s of %s out of order", e.Kind, e.TestID)
		case e.Kind == "testSkipped":
			skipped[e.TestID] = true
		}
	}
	failed := 0
	for id, s := range state {
		if s == 1 {
			return fmt.Errorf("test %s started and never ended", id)
		}
	}
	for id, o := range SwiftOutcomes(run) {
		if state[id] == 0 && !skipped[id] {
			return fmt.Errorf("test %s never ran", id)
		}
		if o == "failed" || o == "error" {
			failed++
		}
	}
	if exit != 0 && exit != 1 || (exit == 0) != (failed == 0) {
		return fmt.Errorf("exit status %d does not agree with %d failed test(s)", exit, failed)
	}
	return nil
}
