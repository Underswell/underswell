package tdd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
)

// A vitest run never passes on a written snapshot. CI=1 only sets the default: test.update of the project's config and
// UPDATE_SNAPSHOT from its config or environment win over it, and a written snapshot passes its test. From Vitest 4.1 a
// -node run is told "none" (observerUpdateWords); on every version the driver also reads the runner's own snapshot
// summary and refuses the whole run.

// snapshotsRefused begins the driver's error of a run that was set to update snapshots or wrote one.
const snapshotsRefused = "the run is refused: the project's configuration or environment lets Vitest write snapshots"

// snapshotsUnknown is the driver's error of a report that does not say what happened to the snapshots.
const snapshotsUnknown = "the run is refused: the vitest report has no snapshot summary"

// snapshotsUnrecorded is the driver's error of an "ng test" that left no record of its snapshot mode.
const snapshotsUnrecorded = "the run is refused: Vitest recorded no snapshot mode: check test.update and the reporters of the project's configuration"

// observerSnapshots is the error of a refused run, its whole text.
type observerSnapshots string

func (e observerSnapshots) Error() string { return string(e) }

// Vitest 1 does not give the summary in its JSON report, so below major 2 the driver adds a reporter of its own that
// saves the summary of the same run beside the report. The reporter and its file are named after --report.
func observerSummaryFile(report string) string { return report + ".snapshots" }

// observerSummaryReporter is the reporter's module: it writes the runner's snapshot summary to the file.
func observerSummaryReporter(file string) []byte {
	nl := string(rune(10))
	return []byte("import { writeFileSync } from " + strconv.Quote("node:fs") + nl +
		"export default class {" + nl +
		"  onInit(ctx) { this.ctx = ctx }" + nl +
		"  onFinished() { writeFileSync(" + strconv.Quote(file) + ", JSON.stringify({ snapshot: this.ctx.snapshot.summary })) }" + nl +
		"}" + nl)
}

// observerSummaryWords is the runner step's argv: for Vitest below 2 an old summary is removed, the reporter is written
// and its word added.
func observerSummaryWords(a ObserverArgs, sys ObserverSystem, argv []string) ([]string, error) {
	if !observerBelowTwo(sys) {
		return argv, nil
	}
	file, module := observerSummaryFile(a.Report), a.Report+".reporter.mjs"
	if err := sys.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := sys.WriteFile(module, observerSummaryReporter(file)); err != nil {
		return nil, err
	}
	return append(slices.Clone(argv), "--reporter="+module), nil
}

// observerSnapshotsOf checks the snapshot summary of the run: the report's own, or below major 2 the saved one.
func observerSnapshotsOf(a ObserverArgs, sys ObserverSystem, report []byte) error {
	if observerBelowTwo(sys) {
		saved, err := sys.ReadFile(observerSummaryFile(a.Report))
		if err != nil {
			return observerSnapshots(snapshotsUnknown)
		}
		report = saved
	}
	return observerSnapshotCheck(report)
}

// observerSnapshotCheck gives an error for a report whose update mode is "all" (didUpdate), that counts a written
// snapshot, new (added) or changed (updated), or that does not give all three under exactly these names. A count of
// written or removed snapshot files, where the report gives one, must be zero. It holds "ng test" too, whose project's
// configuration can turn updating on despite the step's environment.
func observerSnapshotCheck(report []byte) error {
	var result map[string]any
	if err := json.Unmarshal(report, &result); err != nil {
		return err
	}
	s, _ := result["snapshot"].(map[string]any)
	added, a := s["added"].(float64)
	updated, u := s["updated"].(float64)
	all, d := s["didUpdate"].(bool)
	files := ""
	for _, key := range []string{"filesAdded", "filesUpdated", "filesRemoved"} {
		if v, ok := s[key]; ok && v != 0.0 {
			files += fmt.Sprintf(", %s %v", key, v)
		}
	}
	switch {
	case !a || !u || !d:
		return observerSnapshots(snapshotsUnknown)
	case all || added != 0 || updated != 0 || files != "":
		return observerSnapshots(fmt.Sprintf("%s (added %v, updated %v, update all %t%s): commit matching snapshots (below Vitest 4.1 also remove test.update and UPDATE_SNAPSHOT)",
			snapshotsRefused, added, updated, all, files))
	}
	return nil
}
