package tdd

import (
	"fmt"
	"slices"
)

// writesFor is each phase's write paths read by decode: the Analyst's test paths, the Developer's and the
// Refactorer's implementation allowlist, as TaskInput gives them for a Go task.
func writesFor(decode func([]byte) (Input, error)) func([]byte, int) ([]string, error) {
	return func(raw []byte, step int) ([]string, error) {
		in, err := decode(raw)
		if err != nil {
			return nil, err
		}
		switch step {
		case Analyst.Ordinal() - 1:
			return slices.Clone(in.TestPaths), nil
		case Developer.Ordinal() - 1, Refactorer.Ordinal() - 1:
			return slices.Clone(in.Implementation), nil
		}
		return nil, fmt.Errorf("the TDD workflow has no step %d", step+1)
	}
}
