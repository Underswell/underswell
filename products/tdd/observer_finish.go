package tdd

import (
	"errors"
	"fmt"
)

// observerFinish applies the whole-run rules to the decoded files. With zero cases, the decoded files that carry an
// error stay beside the driver's error, so the reason is kept.
func observerFinish(a ObserverArgs, files []VitestFile, depth int, err error, exit int, after []VitestFile, buildErrors string) ([]VitestFile, int) {
	fail := func(kept []VitestFile, format string, args ...any) ([]VitestFile, int) {
		return append(append([]VitestFile{{Path: observerPackage, Error: fmt.Sprintf(format, args...)}}, kept...), after...), 1
	}
	if a.Format == "libtest" && exit != 0 {
		if buildErrors != "" {
			buildErrors = profileNL + buildErrors
		}
		return fail(nil, "the build step exited with code %d%s", exit, buildErrors)
	}
	if a.Format != "libtest" && buildErrors != "" { // the decoded tests stay beside it
		return fail(files, "the build did not complete, exit code %d: %s", exit, buildErrors)
	}
	var refused observerSnapshots
	if errors.As(err, &refused) {
		return fail(nil, "%s", refused)
	}
	if err != nil {
		return fail(nil, "cannot read the %s report: %v", a.Format, err)
	}
	cases, reported := 0, false
	var errs []VitestFile
	for _, f := range files {
		cases += len(f.Cases)
		if f.Error != "" {
			reported = true
			errs = append(errs, f)
		}
		for _, c := range f.Cases {
			reported = reported || c.Status == "failed" || c.Status == "errored"
		}
	}
	switch {
	case cases == 0:
		return fail(errs, "zero cases in the whole run")
	case exit < 0: // a killed runner's report is not the run's, whatever it names
		return fail(nil, "the test step exited with code %d without a reported failure that counts: a signal ended it", exit)
	case exit != 0 && !reported:
		return fail(nil, "the test step exited with code %d without a reported failure", exit)
	}
	return append(files, after...), depth
}
