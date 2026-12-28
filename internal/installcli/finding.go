package installcli

import (
	"errors"
	"fmt"
	"io"
)

// Finding is the result of one preflight check.
type Finding struct {
	Check  string // the check's short name
	OK     bool
	Stop   bool   // a failed check that stops up; false is a warning
	Detail string // one line: what was seen
	Next   string // one line: the next action, when the check failed
}

// reportPreflight prints one line per finding, and the next action under each failed one. It
// answers an error when a failed check stops the command.
func reportPreflight(w io.Writer, found []Finding) error {
	stopped := false
	for _, f := range found {
		mark := "ok  "
		if !f.OK {
			mark = "warn"
			if f.Stop {
				mark = "STOP"
				stopped = true
			}
		}
		fmt.Fprintf(w, "%s %s: %s%s", mark, f.Check, f.Detail, newline)
		if !f.OK {
			fmt.Fprintf(w, "     next: %s%s", f.Next, newline)
		}
	}
	if stopped {
		return errors.New("the preflight stopped: do each next action of a STOP line, then run the command again")
	}
	return nil
}

func passed(check, detail string) Finding { return Finding{Check: check, OK: true, Detail: detail} }

func stop(check, detail, next string) Finding {
	return Finding{Check: check, Stop: true, Detail: detail, Next: next}
}
