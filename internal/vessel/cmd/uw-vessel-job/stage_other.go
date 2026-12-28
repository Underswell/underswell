//go:build !darwin

package main

// The stage verb belongs to the macOS runner; elsewhere the word is not a command and the usage does not
// name it. stageVerbOn is a variable only so that a check can turn it on to exercise the grammar.
const stageUsage = ""

var stageVerbOn = false
