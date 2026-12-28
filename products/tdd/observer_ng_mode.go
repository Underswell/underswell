package tdd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
)

// words is the runner step's argv: for "ng test" an old record is removed, the reporter is written and its word added;
// a nil run is Vitest's, with the words of observerSummaryWords.
func (n *observerNg) words(a ObserverArgs, sys ObserverSystem, argv []string) ([]string, error) {
	if n == nil {
		return observerSummaryWords(a, sys, argv)
	}
	file, module := observerModeFile(a.Report), a.Report+".mode.mjs"
	if err := sys.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := sys.WriteFile(module, observerModeReporter(file)); err != nil {
		return nil, err
	}
	return append(slices.Clone(argv), "--reporters="+module), nil
}

// decode says what a run without a report means; a report counts only when Vitest recorded the mode "none" and then
// goes to inner, which holds it to the snapshot counts.
func (n *observerNg) decode(inner observerDecode) observerDecode {
	if n == nil {
		return inner
	}
	return func(a ObserverArgs, sys ObserverSystem, r observerReport) ([]VitestFile, int, error) {
		if _, err := sys.ReadFile(a.Report); errors.Is(err, os.ErrNotExist) {
			return nil, 0, n.noReport(r.Exit)
		}
		if err := observerModeCheck(a, sys); err != nil {
			return nil, 0, err
		}
		return inner(a, sys, r)
	}
}

// observerModeCheck refuses the run of a report unless the recorded mode is exactly "none"; no record refuses too.
func observerModeCheck(a ObserverArgs, sys ObserverSystem) error {
	var record map[string]any
	raw, err := sys.ReadFile(observerModeFile(a.Report))
	if err == nil {
		err = json.Unmarshal(raw, &record)
	}
	mode, ok := record["mode"].(string)
	switch {
	case err != nil || !ok:
		return observerSnapshots(snapshotsUnrecorded)
	case mode != "none":
		return observerSnapshots(fmt.Sprintf("%s: Vitest ran in the snapshot mode %q: remove test.update and UPDATE_SNAPSHOT from the project's configuration", snapshotsRefused, mode))
	}
	return nil
}
