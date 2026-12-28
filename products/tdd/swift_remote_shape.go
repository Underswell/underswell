package tdd

import (
	"fmt"
	"strings"
	"underswell/internal/vessel/wire"
)

// The shapes of a settled Swift run (nothing calls this yet): P pins failed or invalid; B valid pins, nonzero build,
// tests unrun; T tests exited 0 or 1; Abnormal the tests ended any other way; Other an infrastructure or evidence
// error, never an inferred test failure.
const (
	SwiftShapeP        = "P"
	SwiftShapeB        = "B"
	SwiftShapeT        = "T"
	SwiftShapeAbnormal = "abnormal"
	SwiftShapeOther    = "other"
)

// ReadSwiftShape reads the three steps of a sealed result and returns the pins when valid. The error says why a run is P or Other. A step not run holds no status and no
// error, and none holds both: contradictory evidence is Other. A status outside 0 to 255 is no exit status (Other). The tests end abnormally only by a status above 1 or a
// signal ("signal: ...", no status); any other error means no test process ran.
func ReadSwiftShape(r wire.Result) (string, SwiftPins, error) {
	other := func(format string, a ...any) (string, SwiftPins, error) {
		return SwiftShapeOther, SwiftPins{}, fmt.Errorf("swift shape: "+format, a...)
	}
	if r.Outcome != wire.Completed || len(r.Steps) != 3 {
		return other("outcome %q with %d steps is not a completed run of three", r.Outcome, len(r.Steps))
	}
	var steps [3]wire.StepResult
	copy(steps[:], r.Steps)
	for i, s := range steps {
		if s.N != i+1 {
			return other("step %d is numbered %d", i+1, s.N)
		}
		if (s.NotRun && (s.Exit != nil || s.Error != "")) || (s.Exit != nil && s.Error != "") {
			return other("step %d has contradictory evidence", i+1)
		}
	}
	first, build, tests := steps[0], steps[1], steps[2]
	var pins SwiftPins
	err := fmt.Errorf("the pins step did not exit 0 with whole output")
	whole := !first.Stdout.Truncated && first.Stdout.Total == first.Stdout.Retained && first.Stdout.Retained == int64(len(first.Stdout.Head))
	if first.Exit != nil && *first.Exit == 0 && whole {
		pins, err = ParseSwiftPins(first.Stdout.Head)
	}
	switch {
	case err != nil:
		return SwiftShapeP, SwiftPins{}, fmt.Errorf("swift shape: %w", err)
	case build.Exit == nil:
		return other("the build step has no exit status (error %q)", build.Error)
	case *build.Exit < 0 || *build.Exit > 255:
		return other("the build exit status %d is not a process exit status", *build.Exit)
	case *build.Exit != 0 && tests.NotRun:
		return SwiftShapeB, pins, nil
	case *build.Exit != 0:
		return other("the build exited %d but the tests ran", *build.Exit)
	case tests.Exit == nil && strings.HasPrefix(tests.Error, "signal: "):
		return SwiftShapeAbnormal, pins, nil
	case tests.Exit == nil:
		return other("the tests have no exit status and no signal (error %q)", tests.Error)
	case *tests.Exit == 0 || *tests.Exit == 1:
		return SwiftShapeT, pins, nil
	case *tests.Exit < 0 || *tests.Exit > 255:
		return other("the test exit status %d is not a process exit status", *tests.Exit)
	}
	return SwiftShapeAbnormal, pins, nil
}
