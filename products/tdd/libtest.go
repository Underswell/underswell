package tdd

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Libtest (M0 Rust of 2026-12-06): the JSON lines one Rust test binary writes with --format json -Z unstable-options,
// and its exit status, to one file of the neutral model. The file is the target's source path; titles are the test name
// split at "::". The output must be one suite: its start with test_count, test events (each started test ends once: ok,
// failed or ignored), then its end, whose event and counts agree with the tests and with the exit status (0 for ok, 101
// for failed). Anything else (a damaged event, a repeated or unknown field, an unknown event, an event after the end, a
// binary that stops before the end) fails the file, so a process exit or a crash cannot hide a baseline; libtest's
// warning that a test runs over 60 s ("timeout") changes nothing. A whole line that is no event and no part of one
// (libtestForeign) is output that a test or its child process wrote past libtest's capture to the same standard output:
// no test owns it, and it is skipped. The witness is the failed test's captured stdout, then its message, without the
// panic's thread id and the backtrace note (both differ between runs); a failure with neither has no witness.

// The thread id, and the backtrace note printed after a process's first panic only.
var (
	libtestThread = regexp.MustCompile("(?m)^thread '(.*)' [(][0-9]+[)] panicked at ")
	libtestNote   = regexp.MustCompile("(?m)^note: run with .RUST_BACKTRACE=1. environment variable to display a backtrace$" + profileNL + "?")
)

var libtestFields = map[string]bool{"event": true, "exec_time": true, "failed": true, "filtered_out": true, "ignored": true,
	"measured": true, "message": true, "name": true, "passed": true, "stdout": true, "test_count": true, "type": true}

var libtestStatus = map[string]string{"ok": "passed", "failed": "failed", "ignored": "skipped"}

// libtestEvent is one output line: its string fields, and its counts as numbers.
type libtestEvent struct {
	text   map[string]string
	counts map[string]int
}

// libtestObject decodes one line strictly: one object, closed, each key once, no byte after it.
func libtestObject(line string) (map[string]json.RawMessage, error) {
	bad := fmt.Errorf("is not a libtest event")
	dec := json.NewDecoder(strings.NewReader(line))
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return nil, bad
	}
	raw := map[string]json.RawMessage{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, bad
		}
		name, _ := key.(string)
		if _, seen := raw[name]; seen {
			return nil, fmt.Errorf("has the field %q twice", name)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, bad
		}
		raw[name] = value
	}
	if _, err := dec.Token(); err != nil {
		return nil, bad
	}
	if dec.InputOffset() != int64(len(line)) {
		return nil, bad
	}
	return raw, nil
}

func libtestLine(line string) (libtestEvent, error) {
	raw, err := libtestObject(line)
	if err != nil {
		return libtestEvent{}, err
	}
	ev := libtestEvent{text: map[string]string{}, counts: map[string]int{}}
	for key, value := range raw {
		var s string
		var n float64
		switch {
		case !libtestFields[key]:
			return ev, fmt.Errorf("has the unknown field %q", key)
		case json.Unmarshal(value, &s) == nil:
			ev.text[key] = s
		case json.Unmarshal(value, &n) == nil && key != "exec_time" && n == float64(int(n)) && n >= 0:
			ev.counts[key] = int(n)
		case key != "exec_time" || value[0] == '{' || value[0] == '[':
			return ev, fmt.Errorf("has a field %q that is neither text nor a count", key)
		}
	}
	return ev, nil
}

// libtestForeign says that a record which is no event is output of the program under test and nothing else: a whole line
// (its line feed was read) that does not begin like an object, does not end like one (the torn-off rest of an event
// does) and quotes no key of an event.
func libtestForeign(line string, whole bool) bool {
	t, q := strings.TrimSpace(line), string(rune(34))
	return whole && !strings.HasPrefix(t, "{") && !strings.HasSuffix(t, "}") && !strings.Contains(line, q+"type"+q) && !strings.Contains(line, q+"event"+q)
}

// libtestEnd checks the suite's end against the tests seen, the test_count of its start and the exit status.
func libtestEnd(ev libtestEvent, event string, cases []VitestCase, want, running, exit int) error {
	seen := map[string]int{}
	for _, c := range cases {
		seen[c.Status]++
	}
	got := map[string]int{"passed": ev.counts["passed"], "failed": ev.counts["failed"], "skipped": ev.counts["ignored"]}
	for _, key := range []string{"passed", "failed", "ignored", "measured", "filtered_out"} {
		if _, ok := ev.counts[key]; !ok {
			return fmt.Errorf("the suite's end has no %s count", key)
		}
	}
	switch {
	case running != 0:
		return fmt.Errorf("the suite ends with %d test(s) still running", running)
	case len(cases) != want || got["passed"] != seen["passed"] || got["failed"] != seen["failed"] || got["skipped"] != seen["skipped"]:
		return fmt.Errorf("the suite's counts %v do not match its %d of %d test(s) %v", got, len(cases), want, seen)
	case ev.counts["measured"] != 0 || ev.counts["filtered_out"] != 0:
		return fmt.Errorf("the suite measured or filtered out tests")
	case (event == "failed") != (seen["failed"] != 0):
		return fmt.Errorf("the suite ends %s with %d failed test(s)", event, seen["failed"])
	case event == "ok" && exit != 0 || event == "failed" && exit != 101:
		return fmt.Errorf("the suite ends %s but the test binary exits with status %d", event, exit)
	}
	return nil
}

// libtestCases reads one binary's output into its cases; an error fails the file.
func libtestCases(raw []byte, exit int) ([]VitestCase, error) {
	var cases []VitestCase
	running, done := map[string]bool{}, map[string]bool{}
	started, ended, want, foreign := false, false, 0, 0
	lines := strings.Split(strings.TrimSuffix(string(raw), profileNL), profileNL)
	for i, line := range lines {
		ev, err := libtestLine(line)
		if err != nil && libtestForeign(line, i < len(lines)-1 || strings.HasSuffix(string(raw), profileNL)) {
			if foreign == 0 {
				foreign = i + 1
			}
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("line %d of the libtest output %v", i+1, err)
		}
		kind, event, name := ev.text["type"], ev.text["event"], ev.text["name"]
		switch {
		case ended:
			return nil, fmt.Errorf("line %d of the libtest output follows the suite's end", i+1)
		case kind == "suite" && event == "started" && !started:
			started = true
			var ok bool
			if want, ok = ev.counts["test_count"]; !ok {
				return nil, fmt.Errorf("the suite's start has no test_count")
			}
		case !started:
			return nil, fmt.Errorf("line %d of the libtest output comes before the suite's start", i+1)
		case kind == "test" && event == "started":
			if name == "" || running[name] || done[name] {
				return nil, fmt.Errorf("test %q starts twice or has no name", name)
			}
			running[name] = true
		case kind == "test" && event == "timeout":
			if !running[name] {
				return nil, fmt.Errorf("test %q times out without running", name)
			}
		case kind == "test" && libtestStatus[event] != "":
			if !running[name] {
				return nil, fmt.Errorf("test %q ends without starting", name)
			}
			delete(running, name)
			done[name] = true
			c := VitestCase{Titles: strings.Split(name, "::"), Status: libtestStatus[event]}
			if event == "failed" {
				witness := strings.TrimSpace(libtestThread.ReplaceAllString(libtestNote.ReplaceAllString(ev.text["stdout"], ""), "thread '${1}' panicked at "))
				if m := strings.TrimSpace(ev.text["message"]); m != "" {
					witness = strings.TrimSpace(witness + profileNL + m)
				}
				if witness != "" {
					c.Failures = []string{witness}
				}
			}
			cases = append(cases, c)
		case kind == "suite" && (event == "ok" || event == "failed"):
			ended = true
			if err := libtestEnd(ev, event, cases, want, len(running), exit); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("line %d of the libtest output is an unknown %s event %q", i+1, kind, event)
		}
	}
	if !ended {
		if foreign != 0 {
			return nil, fmt.Errorf("line %d of the libtest output is not a libtest event, and the test binary stops before its suite's end (exit status %d)", foreign, exit)
		}
		return nil, fmt.Errorf("the test binary stops before its suite's end (exit status %d)", exit)
	}
	return cases, nil
}

// LibtestFile maps one test binary's output and exit status to the file of its target's source path.
func LibtestFile(srcPath string, raw []byte, exit int) VitestFile {
	cases, err := libtestCases(raw, exit)
	if err != nil {
		return VitestFile{Path: srcPath, Error: err.Error()}
	}
	return VitestFile{Path: srcPath, Cases: cases}
}
