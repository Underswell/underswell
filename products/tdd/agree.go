package tdd

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/product"
)

// agree is the test-result kind's agreement: the recorded run of the observer on commit and the verifier's re-run on
// the candidate snapshot agree only when both name commit, the same observer pin and the same command, have the same
// exit code, neither timed out, and their passed, failed, skipped and failed-package sets are equal. There is one
// tolerance, for passed names of cases that change from run to run (changing). Durations, output output digests and
// byte counts change from run to run and are not compared. A truncated output on either side cannot be compared, so
// it is a disagreement.
func agree(commit string, recorded, rerun json.RawMessage) product.Agreement {
	r, err := Decode(recorded)
	if err != nil {
		return product.Agreement{Reason: "the recorded result does not decode: " + err.Error()}
	}
	v, err := Decode(rerun)
	if err != nil {
		return product.Agreement{Reason: "the re-run's result does not decode: " + err.Error()}
	}
	if r.Truncated || v.Truncated {
		return product.Agreement{Reason: fmt.Sprintf("truncated output cannot be compared (recorded truncated=%v, re-run truncated=%v)", r.Truncated, v.Truncated)}
	}
	var diffs []string
	differ := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }
	if r.Commit != commit || v.Commit != commit {
		differ("commit: recorded %s, re-run %s, final commit %s", r.Commit, v.Commit, commit)
	}
	if r.ObserverPin != v.ObserverPin || r.OutputCap != v.OutputCap || r.TmpfsLimitBytes != v.TmpfsLimitBytes || r.DataTmpfsLimitBytes != v.DataTmpfsLimitBytes {
		differ("observer pin: recorded %d (cap %d, tmpfs limit %d, data tmpfs limit %d), re-run %d (cap %d, tmpfs limit %d, data tmpfs limit %d)",
			r.ObserverPin, r.OutputCap, r.TmpfsLimitBytes, r.DataTmpfsLimitBytes, v.ObserverPin, v.OutputCap, v.TmpfsLimitBytes, v.DataTmpfsLimitBytes)
	}
	if !slices.Equal(r.Command, v.Command) {
		differ("command: recorded %q, re-run %q", r.Command, v.Command)
	}
	if r.ExitCode != v.ExitCode {
		differ("exit code: recorded %d, re-run %d", r.ExitCode, v.ExitCode)
	}
	if r.TimedOut || v.TimedOut {
		differ("timed out: recorded %v, re-run %v", r.TimedOut, v.TimedOut)
	}
	for _, set := range []struct {
		name            string
		recorded, rerun []string
	}{
		{"passed", r.Passed, v.Passed}, {"failed", r.Failed, v.Failed},
		{"skipped", r.Skipped, v.Skipped}, {"failed_packages", r.FailedPackages, v.FailedPackages},
		{"skip records", recordLines(r), recordLines(v)},
		{"unchecked", r.Unchecked, v.Unchecked},
		{"skip packages", skipsOf(r).Packages, skipsOf(v).Packages},
	} {
		if !sameSet(set.recorded, set.rerun) {
			why := ""
			if set.name == "passed" {
				var names []string
				if names, why = changing(r.Command, set.recorded, set.rerun); why == "" {
					why = unpassedTest(r.Command, names, set.recorded)
				}
				if why == "" {
					continue
				}
				why += ": "
			}
			differ("%s: %srecorded [%s], re-run [%s]", set.name, why, strings.Join(set.recorded, " "), strings.Join(set.rerun, " "))
		}
	}
	two := contradictory(r) // each name once, of either run
	for _, name := range contradictory(v) {
		if !slices.Contains(two, name) {
			two = append(two, name)
		}
	}
	if len(two) > 0 && len(diffs) == 0 {
		differ("contradictory outcomes of %s", strings.Join(two, " "))
	}
	if len(diffs) > 0 {
		return product.Agreement{Reason: "the re-run disagrees with the recorded result: " + strings.Join(diffs, "; ")}
	}
	return product.Agreement{Agree: true}
}

// recordLines is one quoted line for each skip record of r.
func recordLines(r Payload) []string {
	var out []string
	for _, k := range skipsOf(r).Records {
		out = append(out, fmt.Sprintf("%q %q %v", k.Package, k.Test, k.Group))
	}
	return out
}

// sameSet compares two lists as sets of names that each appear once: a list with a name twice
// is never equal to a set.
func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}
