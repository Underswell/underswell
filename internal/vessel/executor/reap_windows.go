package executor

import (
	"errors"
	"fmt"
)

// BecomeSubreaper is unsupported on Windows: the Linux child subreaper (PR_SET_CHILD_SUBREAPER)
// does not exist there, so orphaned descendants are never adopted by this process.
func BecomeSubreaper() error {
	return fmt.Errorf("linux child subreaper on windows: %w", errors.ErrUnsupported)
}
