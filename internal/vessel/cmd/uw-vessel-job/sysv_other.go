//go:build !darwin

package main

import "errors"

// The verbs sweep and census read a macOS machine; elsewhere the helper does not know them: the words
// are not parsed and the usage does not name them. sysvVerbOn is a variable only so that a check can
// turn it on to exercise the grammar of the verbs.
var sysvVerbOn = false

const sysvUsage = ""

func sysvHostOf() sysvHost {
	refuse := errors.New("the sweep and census verbs run only on macOS")
	return sysvHost{
		account: func() (string, uint32, error) { return "", 0, refuse },
		list:    func() (string, error) { return "", refuse },
		remove:  func(sysvObject) error { return refuse },
	}
}
