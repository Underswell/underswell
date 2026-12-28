//go:build !darwin

package main

import "errors"

// The pins verb reads a macOS machine; elsewhere the helper only refuses it.
var errPinsNotDarwin = errors.New("the pins verb runs only on macOS")

// Off macOS the helper does not know the verb: the word is not parsed and the usage does not name it.
// pinsVerbOn is a variable only so that a check can turn it on to exercise the grammar of the verb.
var pinsVerbOn = false

const pinsUsage = ""

func pinsHost() (pinHost, error) { return pinHost{}, errPinsNotDarwin }
