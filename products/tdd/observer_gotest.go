package tdd

import (
	"fmt"
	"io"
)

// observerGoTest runs the gotest format: after observerPrepare, the steps before the test step, then the test step,
// whose stdout is already the go test -json stream: it is the driver's stdout as it is, and the test step's exit code
// is the driver's. A failure before the test step is one failed package of the driver, with no test, and exit 1. The
// test step is the last (checkRunner). After it exits 0, observerCrossTargets.
func observerGoTest(a ObserverArgs, sys ObserverSystem, stdout, stderr io.Writer) int {
	fail := func(files []VitestFile) int {
		stream, _ := ProfileStream(files, 1)
		if _, err := stdout.Write(stream); err != nil {
			return observerFailedExit
		}
		return 1
	}
	root, tree, failed := observerPrepare(a, sys)
	if failed != nil {
		return fail(failed)
	}
	for i, step := range a.Steps {
		out := stderr
		if i == a.Runner {
			out = stdout
		}
		code, err := sys.Run(a.stepDir(root, i), step.Argv, out, stderr)
		switch {
		case err != nil: // a step that did not start wrote nothing
			return fail([]VitestFile{{Path: observerPackage, Error: fmt.Sprintf("step %s did not run: %v", step.Name, err)}})
		case i < a.Runner && code != 0:
			return fail([]VitestFile{{Path: step.Name, Error: fmt.Sprintf("step %s exited with code %d", step.Name, code)}})
		case i == a.Runner && code == 0:
			return observerCrossTargets(a, sys, root, tree, stdout, stderr)
		case i == a.Runner && code < 0: // the stream is out already: a failed package of the driver refuses it
			return fail([]VitestFile{{Path: observerSignalPackage, Error: fmt.Sprintf("step %s exited with code %d, ended by a signal", step.Name, code)}})
		case i == a.Runner:
			return code
		}
	}
	return 1
}
