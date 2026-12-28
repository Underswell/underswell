package engine

import "underswell/internal/sandbox"

// soleRefusal gives the tree reader's refusal that err is, and nil when err holds any other error beside it or the
// reader did not end by an exit status of its own: such an error is never read as a file left out.
func soleRefusal(err error) *sandbox.TreeReadRefusal {
	for {
		switch e := err.(type) {
		case *sandbox.TreeReadRefusal:
			if e.Exit <= 0 {
				return nil
			}
			return e
		case interface{ Unwrap() []error }:
			all := e.Unwrap()
			if len(all) != 1 {
				return nil
			}
			err = all[0]
		case interface{ Unwrap() error }:
			err = e.Unwrap()
		default:
			return nil
		}
	}
}
