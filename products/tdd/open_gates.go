package tdd

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/openresult"
	"underswell/internal/product"
)

// The open workflow's own gates: red and green from the judge's result, and the protected test. Predecessor, lineage
// and pin are the ones of every TDD workflow.
func openPhaseGates() []PhaseGate {
	gates := PhaseGates()
	for i, g := range gates {
		switch g.Name {
		case GateAnalystRed:
			gates[i].Judge = openRed
		case GateDeveloperGreen, GateRefactorerGreen:
			gates[i].Judge = openGreen
		case GateProtected:
			gates[i].Judge = openProtected
		}
	}
	return gates
}

func openNo(format string, args ...any) product.Judgment {
	return product.Judgment{Reason: fmt.Sprintf(format, args...)}
}

// lastLines is the end of a command's output, as a reason shows it.
func lastLines(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	out := strings.Join(lines[max(0, len(lines)-15):], "\n")
	return strings.ToValidUTF8(out[max(0, len(out)-2000):], "")
}

// couldNotRun is a command that says nothing about the test: the time limit (124), not executable (126), not found
// (127), a signal, or no end at all.
func couldNotRun(exit int) bool {
	return exit < 0 || exit == 124 || exit == 126 || exit == 127 || exit >= 128
}

// absent is a red whose command ended with 127 by itself: a program is not there, as when the build that the change
// needs has still to make it. The green, which builds, gets no such excuse. It is no red when a case passed.
func absent(r *openresult.Result) bool {
	return r.Phase == "red" && r.One.Exit == 127 && r.One.Cmd != "" && r.Seen != "passed" && !slices.Contains(r.Notes, openresult.NoCase)
}

// saysNothing is a run whose command for the new test shows neither that the test fails nor that it passes.
func saysNothing(r *openresult.Result) bool { return couldNotRun(r.One.Exit) && !absent(r) }

// unprepared is a run whose preparation failed: its command for the new test did not run.
func unprepared(r *openresult.Result) bool {
	return slices.ContainsFunc(r.Setup, func(s openresult.Run) bool { return s.Exit != 0 })
}

// judged is the judge's result of the phase, or why there is none or no test could be run.
func judged(s PhaseSet) (openresult.Result, *product.Judgment) {
	p := s.Phase.Result
	if p.Open == nil {
		j := openNo("Underswell could not judge this run (exit status %d, timed out %v)", p.ExitCode, p.TimedOut)
		return openresult.Result{}, &j
	}
	o := *p.Open
	for _, r := range o.Setup {
		if r.Exit != 0 && r.Cmd == "" {
			j := openNo("Underswell could not run the test: %s", r.Output)
			return o, &j
		}
		if r.Exit != 0 {
			j := openNo("Underswell could not run the test: %q ended with status %d:\n%s", r.Cmd, r.Exit, lastLines(r.Output))
			return o, &j
		}
	}
	if o.One.Exit == 125 {
		j := openNo("the command for the new test ended with 125, a status that Underswell cannot read as a test result")
		return o, &j
	}
	if saysNothing(&o) {
		j := openNo("Underswell could not run the test: %q ended with status %d:\n%s", o.One.Cmd, o.One.Exit, lastLines(o.One.Output))
		return o, &j
	}
	return o, nil
}

// What Underswell counted of a case that fits the name of the new test, and no more than that.
const (
	likeFails  = "Underswell counted a matching case as failed"
	likePasses = "Underswell counted a matching case with no failure or skip"
	allSkipped = "Underswell counted the new test as skipped: no case of it ran with the change"
)

// notes are the sentences that a passing reason carries beside the verdict.
func notes(o openresult.Result) string {
	var out string
	if len(o.Flaky) > 0 {
		out += "; a failure of the first run that the second did not confirm: " + strings.Join(o.Flaky, ", ")
	}
	for _, n := range o.Notes {
		out += "; " + n
	}
	return out
}

func openRed(s PhaseSet) product.Judgment {
	o, no := judged(s)
	switch {
	case no != nil:
		return *no
	case absent(&o):
		return product.Judgment{Passed: true, Reason: "The command for the new test ended with 127 without the change, as when a program is not found. The change must bring what is missing" + notes(o) + ":" + fmt.Sprintln() + lastLines(o.One.Output)}
	case o.One.Exit == 0:
		return openNo("the command for the new test ends with 0 without the change, so there is no red:\n%s", lastLines(o.One.Output))
	}
	said := "; Underswell could not establish from the collected cases that the new test failed"
	switch o.Seen {
	case "failed":
		said = "; " + likeFails
	case "passed":
		said = "; but " + likePasses + ": look whether the new test is what fails"
	}
	return product.Judgment{Passed: true, Reason: "The command for the new test fails without the change" + said + notes(o) + ":\n" + lastLines(o.One.Output)}
}

func openGreen(s PhaseSet) product.Judgment {
	o, no := judged(s)
	switch {
	case no != nil:
		return *no
	case o.One.Exit != 0:
		said := ""
		if o.Seen == "failed" {
			said = "; " + likeFails
		}
		return openNo("the command for the new test ends with %d%s:\n%s%s", o.One.Exit, said, lastLines(o.One.Output), unshown(o))
	case o.Seen == "failed":
		return openNo("%s:\n%s", likeFails, lastLines(o.One.Output))
	case o.Seen == "skipped":
		return openNo("%s", allSkipped)
	case len(o.Broken) > 0:
		var out string
		for _, r := range o.All {
			if r.Exit != 0 {
				out += "\n" + lastLines(r.Output)
			}
		}
		said := "broken by the change"
		if slices.Contains(o.Notes, openresult.Uncompared) {
			said = "fails now, and could not be compared with the earlier commit"
		}
		return openNo("%s: %s%s%s", said, strings.Join(o.Broken, ", "), notes(o), out)
	}
	reason, passed, counted := "The command for the new test ends with 0 now; Underswell could not establish from the collected cases that the new test passed", 0, false
	if o.Seen == "passed" {
		reason = "The command for the new test ends with 0 now; " + likePasses
	}
	for _, r := range o.All {
		passed, counted = passed+r.Passed, counted || r.Counted
	}
	if counted {
		reason += fmt.Sprintf(". %d passed", passed)
	}
	if len(o.Before) > 0 {
		reason += fmt.Sprintf(", %d failed before too (%s)", len(o.Before), strings.Join(o.Before[:min(len(o.Before), maxNamed)], ", "))
	}
	return product.Judgment{Passed: true, Reason: reason + notes(o)}
}

// openProtected: the file of the named test is the protected test. The Analyst writes it and may add files, but no
// other present file changes; from the Developer on it stays as the Analyst left it, and every other present test file
// that was touched is named.
func openProtected(s PhaseSet) product.Judgment {
	p, file := s.Phase, s.Phase.Input.TestPaths[0]
	named := func(es []ManifestEntry) []ManifestEntry {
		return slices.DeleteFunc(slices.Clone(es), func(e ManifestEntry) bool { return e.Path != file })
	}
	if p.phase() == Analyst {
		if p.StartManifest == nil {
			return openNo("the analyst phase has no start manifest")
		}
		if changed := gitlinksChanged(p.StartManifest.Entries, p.Manifest.Entries); len(changed) > 0 {
			return openNo("a submodule may not change: %s", strings.Join(changed, ", "))
		}
		had := map[string]bool{}
		for _, e := range p.StartManifest.Entries {
			had[e.Path] = true
		}
		old := slices.DeleteFunc(slices.Clone(p.Manifest.Entries), func(e ManifestEntry) bool { return !had[e.Path] })
		if changed := changedPaths(p.StartManifest.Entries, old, []string{file}, false); len(changed) > 0 {
			return openNo("only %s may change for the new test; changed: %s", file, strings.Join(changed, ", "))
		}
		if len(named(p.Manifest.Entries)) == 0 {
			return openNo("there is no file %s with the new test", file)
		}
		return product.Judgment{Passed: true}
	}
	if len(s.Predecessors) == 0 || p.Input.ProtectedManifest == nil || *p.Input.ProtectedManifest != s.Predecessors[0].ManifestRef {
		return openNo("the input does not name the analyst's manifest")
	}
	an := s.Predecessors[0].Manifest.Entries
	if changed := gitlinksChanged(an, p.Manifest.Entries); len(changed) > 0 {
		return openNo("a submodule may not change: %s", strings.Join(changed, ", "))
	}
	if behindLinksChanged(an, p.Manifest.Entries, file) {
		return openNo("the protected test %s changed", file)
	}
	var touched []string
	for _, path := range changedPaths(an, p.Manifest.Entries, nil, false) {
		if strings.Contains(strings.ToLower(path), "test") && slices.ContainsFunc(an, func(e ManifestEntry) bool { return e.Path == path }) {
			touched = append(touched, path)
		}
	}
	if len(touched) > 0 {
		return product.Judgment{Passed: true, Reason: "other test files changed: " + strings.Join(touched, ", ")}
	}
	return product.Judgment{Passed: true}
}

// brokeMore says whether the second run broke what the first did not: a name more often than the first named it, or a
// command whose run is not excused by the one of the first. A name counts for the command that showed it, and only
// where that run ended alike and got as far.
func brokeMore(a, b *openresult.Result) bool {
	stock := append(slices.Clone(a.Before), a.Broken...)
	of := func(all []openresult.Run, is func(openresult.Run) bool) (r openresult.Run, found bool) {
		if i := slices.IndexFunc(all, is); i >= 0 {
			return all[i], true
		}
		return r, false
	}
	first := func(now openresult.Run) (openresult.Run, bool) {
		return of(a.All, func(r openresult.Run) bool { return r.Cmd == now.Cmd })
	}
	more := func(n string) bool {
		now, command := of(b.All, func(r openresult.Run) bool { return r.Label() == n })
		then, _ := first(now)
		if command {
			n = then.Label() // its status may differ in one kind of end
		}
		i := slices.Index(stock, n)
		if i < 0 {
			return true
		}
		stock = slices.Delete(stock, i, i+1)
		return command && openresult.Worse(then, now) != ""
	}
	for _, n := range b.Before { // what the second run excused itself is taken first
		more(n)
	}
	return slices.ContainsFunc(b.Broken, func(n string) bool {
		if more(n) {
			return true
		}
		shows := func(now openresult.Run) bool { return slices.Contains(now.FailedNames, n) }
		// One command that showed it to both is enough: in another one it may have failed only once.
		return slices.ContainsFunc(b.All, shows) && !slices.ContainsFunc(b.All, func(now openresult.Run) bool {
			then, _ := first(now)
			return shows(now) && shows(then) && openresult.Narrower(then, now) == ""
		})
	})
}

// agreeOpen: the verifier's run in a container that never had an agent gives the same verdict for the new test and
// breaks nothing that the first run did not.
func agreeOpen(commit string, recorded, rerun json.RawMessage) product.Agreement {
	r, err := decodeOpen(recorded)
	v, err2 := decodeOpen(rerun)
	if err != nil || err2 != nil {
		return product.Agreement{Reason: fmt.Sprintf("the second run did not agree: a result does not decode (%v, %v)", err, err2)}
	}
	why, quiet := "", false // quiet: no output of the commands in the reason
	// shown is a run's output of the new test, or of the setup command that failed: then the test did not run.
	shown := func(o *openresult.Result) string {
		for _, s := range o.Setup {
			if s.Exit != 0 && s.Cmd == "" {
				return lastLines(s.Output)
			}
			if s.Exit != 0 {
				return fmt.Sprintf("%q ended with status %d:", s.Cmd, s.Exit) + fmt.Sprintln() + lastLines(s.Output)
			}
		}
		return lastLines(o.One.Output)
	}
	repair := func(o *openresult.Result) string {
		for _, s := range o.Setup {
			if s.Exit < 0 && s.Cmd == "" { // only NoInstall
				return "; second run: " + lastLines(s.Output)
			}
		}
		return ""
	}
	a, b := r.Open, v.Open
	switch {
	case a == nil || b == nil:
		why = "one of the runs could not judge"
	case r.Commit != commit || v.Commit != commit || a.Test != b.Test || a.Phase != b.Phase:
		why = "the runs are not of the same commit, test and phase"
	case unprepared(a) && unprepared(b): // they do not differ; the gate of the test says what failed
		return product.Agreement{Reason: "neither run could set the project up" + repair(b)}
	case !unprepared(a) && unprepared(b): // it has no status of the new test to compare
		why, quiet = "the second run could not set the project up", a.One.Exit == 125 // status 125 is told without output
	case unprepared(a) && !unprepared(b):
		why, quiet = "the first run could not set the project up", b.One.Exit == 125
	case !unprepared(a) && !unprepared(b) && (a.One.Exit == 125) != (b.One.Exit == 125):
		why, quiet = fmt.Sprintf("the command for the new test ended with status %d, then %d", a.One.Exit, b.One.Exit), true
	case (a.One.Exit == 0) != (b.One.Exit == 0) || saysNothing(a) != saysNothing(b):
		why = fmt.Sprintf("the new test ended with status %d, then %d", a.One.Exit, b.One.Exit)
	case b.Phase == "green" && b.Seen == "skipped":
		why, quiet = "the second run: "+allSkipped, true
	case b.One.Exit == 0 && b.Seen == "failed" && a.Seen != "failed": // both: they agree, and the gate refuses
		why, quiet = "the second run: "+likeFails+", though the command for the new test ended with status 0", true
	case brokeMore(a, b):
		why = "the second run broke "
		if slices.Contains(b.Notes, openresult.Uncompared) {
			why = "the two runs do not agree about what fails or about how much ran, and neither was compared with " +
				"the earlier commit (this project runs on another machine): "
		}
		why += strings.Join(b.Broken, ", ")
	default:
		return product.Agreement{Agree: true}
	}
	if quiet {
		return product.Agreement{Reason: "the second run did not agree: " + why + repair(b)}
	}
	first, second := "", ""
	if a != nil && b != nil {
		first, second = shown(a), shown(b)
	}
	return product.Agreement{Reason: fmt.Sprintf("the second run did not agree: %s\nfirst run:\n%s\nsecond run:\n%s", why, first, second)}
}
