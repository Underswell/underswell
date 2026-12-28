package tdd

import (
	"fmt"

	"underswell/internal/product"
)

// observerNotRunExit is the exit code a shell gives a command it cannot find: the observer run of the test result ended with it.
const observerNotRunExit = 127

// observerNotRun says what an empty observer stream means when the recorded test result exited with observerNotRunExit:
// the observer never ran, because the sandbox image has no uw-test-observer. Any other case keeps err.
func observerNotRun(stream []byte, result product.Record, err error) error {
	if len(stream) != 0 {
		return err
	}
	p, derr := Decode(result.Payload)
	if derr != nil || p.ExitCode != observerNotRunExit {
		return err
	}
	return fmt.Errorf("the observer did not run (exit code %d: the sandbox image has no uw-test-observer): %w", p.ExitCode, err)
}
