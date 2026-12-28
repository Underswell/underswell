package openimage

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
)

// readEntered takes the script's lines and status. Docker's statuses, a time limit, a signal and a cancellation
// are all the helper's failure.
func readEntered(out string, err error) Entered {
	r := Entered{Outcome: Connected}
	var exit *exec.ExitError
	if err != nil {
		r.Outcome, r.Err = VisitHelper, err
		if errors.As(err, &exit) {
			r.Outcome = outcomes[exit.ExitCode()]
		}
	}
	head, list, ran := bytes.Cut([]byte(out), []byte("\nsystem="))
	for _, line := range strings.Split(string(head), "\n") {
		name, value, _ := strings.Cut(line, "=")
		switch name {
		case "key":
			r.KeyPrint = value
		case "hostkey":
			r.HostKey = value
		case "fingerprint":
			r.Fingerprint = value
		case "offered":
			r.Offered = value
		}
	}
	if ran {
		system, rest, _ := strings.Cut(string(list), "\n")
		r.System = system
		if whole := r.read(rest); (!whole || r.Partial) && r.Outcome == Connected {
			r.Outcome = Incomplete
		}
	} else if r.Outcome == Connected {
		r.Outcome = VisitHelper
	}
	// A visit counts only with the system and the end mark: without both the machine did not answer.
	if (r.Outcome == Connected || r.Outcome == Incomplete) && (r.System == "" || !r.Whole) {
		r.Outcome = NoAnswer
	}
	return r
}
