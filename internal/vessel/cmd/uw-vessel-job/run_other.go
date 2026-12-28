//go:build !darwin && !windows

package main

import "errors"

// The confinement is a macOS facility; elsewhere the helper runs the step as before. runConfined is a
// variable only so that a check can turn it on to exercise the argument list.
var runConfined = false

func fdPathOf(fd int) (string, error) {
	return "", errors.New("the path of a descriptor is read on macOS only")
}
