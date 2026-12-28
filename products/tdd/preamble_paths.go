package tdd

import "strings"

// mayHoldTests: an implementation entry that is a directory, or whose path names a test, a spec or a fixture, may hold
// test files the Developer and the Refactorer are allowed to change (Go and React inputs accept such entries); the text
// then forbids only a change to the required test, which lies in the test paths.
func mayHoldTests(paths []string) bool {
	for _, p := range paths {
		l := strings.ToLower(p)
		if strings.HasSuffix(p, "/") || strings.Contains(l, "test") || strings.Contains(l, "spec") || strings.Contains(l, "fixture") {
			return true
		}
	}
	return false
}
