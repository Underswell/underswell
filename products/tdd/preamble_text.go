package tdd

import "strings"

// Preamble is the text for one phase of a task with input in, starting from the commit base.
func Preamble(phase Phase, base string, in Input) string {
	return fit(extrasFor(phase, in), func(x extras) string { return preambleWith(phase, base, in, x) })
}

// gradlePreamble is Preamble for an attempt that builds with Gradle.
func gradlePreamble(phase Phase, base string, in Input) string {
	return fit(gradleExtrasFor(phase, in), func(x extras) string { return preambleWith(phase, base, in, x) })
}

// preambleWith is the preamble with the sentences x.
func preambleWith(phase Phase, base string, in Input, x extras) string {
	test, impl := in.RequiredTest, strings.Join(in.Implementation, ", ")
	baseline := "none"
	if len(in.BaselineTests) > 0 {
		baseline = strings.Join(in.BaselineTests, ", ")
	}
	tests := "Do not change any test file."
	if mayHoldTests(in.Implementation) {
		tests = "Leave the required test as it is."
	}
	commit := "Your work is recorded only when you call the commit tool, which commits on top of the base commit " + base +
		". Do not end your turn before you have called commit."
	var name, body string
	switch phase {
	case Analyst:
		name = "1 of 3: Analyst"
		body = "This phase writes the required test the task names (Underswell records it as " + test + ") in a new file under the test paths (" + strings.Join(in.TestPaths, ", ") +
			"), so that it fails because the behaviour the task describes is missing. Do not change any existing file, and do not write the implementation: the next phase does." +
			" Its failure message must be the same on every run, so it must not print temporary paths, times or random values: Underswell compares the recorded and the replayed failure." +
			" The required test checks every requirement the task states, so that it fails while any one of them is missing; a requirement no test can observe is named in the commit message as not covered by a test." +
			x.titles + x.rule + x.others + x.readBack
	case Developer:
		name = "2 of 3: Developer"
		body = "The previous phase committed the required test (Underswell records it as " + test + "), and it fails at the base commit. This phase changes only the implementation paths (" + impl +
			") so that the required test and the baseline tests (" + baseline + ") pass. " + tests + x.others + x.files + x.green + " Make the smallest change that does it; what the task leaves to the Refactorer waits for it."
	default:
		name = "3 of 3: Refactorer"
		body = "The previous phases made the required test (" + test + ") and the baseline tests (" + baseline + ") pass at the base commit. This phase may improve the implementation paths (" + impl +
			") without changing behaviour, none failing. " + tests + x.others + x.files + x.green
		commit = "If the task names a change for this phase, or you improve something, your work is recorded only when you call the commit tool, which commits on top of the base commit " +
			base + "; do not end your turn before you have called commit. If the task names no change for this phase and nothing needs improving, change no file and end without a commit: the phase then keeps the base commit (refactor-unchanged)."
	}
	body += x.checks
	return strings.Join([]string{
		"Underswell TDD workflow, phase " + name + ". The task below is the same text for all three phases: do only this phase's part of it.",
		"You work with file tools only (list_dir, read_file, write_file, replace_text, commit) and cannot run commands or tests.",
		body, commit, "The task follows.",
	}, string(rune(10)))
}
