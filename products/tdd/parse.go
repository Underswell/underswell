package tdd

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// event is the part of a `go test -json` event the tool reads.
type event struct {
	Action     string
	Package    string
	Test       string
	Output     string
	OutputType string
}

// parse reads the names of the tests that passed, failed and were skipped, and the packages
// that failed without a failing test, from a `go test -json` stream. A line that is not an
// event (the cut end of a truncated stream, or text) is ignored; the digest of the whole kept
// output is what the evidence rests on. Names are "package.Test", in the order they finished,
// and each appears once.
func parse(stream []byte) (passed, failed, skipped, failedPackages []string) {
	add := func(list *[]string, name string) {
		if !slices.Contains(*list, name) {
			*list = append(*list, name)
		}
	}
	for _, line := range bytes.Split(stream, []byte("\n")) {
		var ev event
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil {
			continue
		}
		switch {
		case ev.Test == "" && ev.Action == "fail":
			add(&failedPackages, ev.Package)
		case ev.Test == "":
		case ev.Action == "pass":
			add(&passed, ev.Package+"."+ev.Test)
		case ev.Action == "fail":
			add(&failed, ev.Package+"."+ev.Test)
		case ev.Action == "skip":
			add(&skipped, ev.Package+"."+ev.Test)
		}
	}
	return passed, failed, skipped, failedPackages
}

// incomplete names the first package of the stream that started (its package-level start event) and
// did not end (no package-level pass, fail or skip after it), or is "" when there is none. A run of
// go test that exits 0 ends every package it starts.
func incomplete(stream []byte) string {
	var open []string
	for line := range bytes.Lines(stream) {
		var ev event
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil || ev.Test != "" {
			continue
		}
		switch ev.Action {
		case "start":
			open = append(open, ev.Package)
		case "pass", "fail", "skip":
			open = slices.DeleteFunc(open, func(p string) bool { return p == ev.Package })
		}
	}
	if len(open) == 0 {
		return ""
	}
	return open[0]
}

// untested reads the lines of standard output that no test owns: the build output ("build-output"
// events) and the package's own output (a panic or an exit in init, or after a test), in order,
// without blank lines and without the "frame" lines go test adds (FAIL, ok). They say why a package
// failed when no test failed by name.
func untested(stream []byte) []string {
	var lines []string
	for _, line := range bytes.Split(stream, []byte("\n")) {
		var ev event
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil {
			continue
		}
		if ev.Action != "build-output" && (ev.Action != "output" || ev.Test != "" || ev.OutputType == "frame") {
			continue
		}
		if l := strings.TrimSpace(ev.Output); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}
