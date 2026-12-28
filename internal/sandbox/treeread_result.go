package sandbox

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"underswell/internal/sourcedriver"
)

// TreeReadRefusal is the reader's one failure code (a code of sourcedriver.ReadCodes or sourcedriver.CodeTreeTooLarge).
// Exit is the exit status of its container, -1 when a signal ended the command.
type TreeReadRefusal struct {
	Code string
	Exit int
}

func (r *TreeReadRefusal) Error() string { return "tree read: refused: " + r.Code }

func treeResult(out Capped, runErr error, timedOut bool, limit time.Duration) ([]byte, error) {
	switch {
	case timedOut:
		return nil, fmt.Errorf("%w of %ds", ErrTargetReadTimeout, int(limit/time.Second))
	case runErr != nil:
		return nil, fmt.Errorf("tree read: the container did not run: %w", runErr)
	case out.StdoutTotal > sourcedriver.TreeReadCap || out.StderrTotal > sourcedriver.DiagnosticCap:
		return nil, errors.New("tree read: output past its bound")
	case out.ExitCode == 0:
		return out.Stdout, nil
	}
	code, ok := strings.CutSuffix(string(out.Stdout), string(rune(10)))
	if ok && !strings.Contains(code, string(rune(10))) && (slices.Contains(sourcedriver.ReadCodes, code) || code == sourcedriver.CodeTreeTooLarge) && out.ExitCode <= 2 {
		return nil, &TreeReadRefusal{Code: code, Exit: out.ExitCode}
	}
	return nil, fmt.Errorf("tree read: exit %d with a result that is not one of the fixed results", out.ExitCode)
}
