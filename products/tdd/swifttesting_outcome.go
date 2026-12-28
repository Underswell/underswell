package tdd

// SwiftOutcomes is the outcome of each function test by id: passed, failed (an expectation failed), error (a thrown error) or
// skipped. A known issue changes nothing.
func SwiftOutcomes(run SwiftRun) map[string]string {
	out := map[string]string{}
	for _, t := range run.Tests {
		if t.Kind == "function" {
			out[t.ID] = "passed"
		}
	}
	for _, e := range run.Events {
		cur, ok := out[e.TestID]
		switch {
		case !ok || cur == "error":
		case e.Kind == "testSkipped" && cur == "passed":
			out[e.TestID] = "skipped"
		case e.Kind == "issueRecorded" && !e.Known && e.Thrown:
			out[e.TestID] = "error"
		case e.Kind == "issueRecorded" && !e.Known:
			out[e.TestID] = "failed"
		}
	}
	return out
}
