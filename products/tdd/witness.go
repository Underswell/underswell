package tdd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Witness is the trusted collector of the Red witness: from the observer's complete `go test -json`
// stream, the assertion output of test ("<package>.<Test>", as the observer records names). The
// output is the text of the "output" events of type "error" (what t.Error, t.Errorf and t.Fatal
// write) of the test and its subtests, in stream order: never a t.Log line, a frame or anything an
// agent wrote elsewhere. Times and elapsed values are not part of it, so an agreeing re-run gives
// the same witness.
//
// It fails when the witness cannot be recovered faithfully: an empty, cut or non-JSON stream; the
// test absent, or present without exactly one fail action (os.Exit leaves none); its test binary
// not finished (a panic or an exit leaves no package "FAIL" frame; and the package's one terminal
// event must be its last event and a "fail": a stream cut at a line boundary has none); no
// assertion output; an output
// over MaxWitnessBytes. The analyst-red gate judges the rest of the run (baseline, skips, other
// failures, timeout and truncation) from the recorded result.
func Witness(stream []byte, test string) (FailureWitness, error) {
	if len(stream) == 0 {
		return FailureWitness{}, errors.New("no Red witness: the stream is empty")
	}
	if stream[len(stream)-1] != '\n' {
		return FailureWitness{}, errors.New("no Red witness: the stream is incomplete (it does not end a line)")
	}
	var out strings.Builder
	var pkg string
	fails, framed := 0, map[string]bool{}
	// the driver's error that says why the run gave no result
	none := ""
	ended := map[string]string{} // a package's terminal action; "" once it is followed or repeated
	terminals := map[string]int{}
	ran := map[string]int{}     // a package's events of a test
	last := map[string]string{} // a package's last terminal action
	errored := map[string][]string{}
	for i, line := range bytes.Split(stream[:len(stream)-1], []byte("\n")) {
		var ev event
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil {
			return FailureWitness{}, fmt.Errorf("no Red witness: line %d of the stream is not a test event", i+1)
		}
		if _, done := ended[ev.Package]; done {
			ended[ev.Package] = "" // an event after the package's terminal event
		}
		if ev.Test == "" {
			switch {
			case ev.Action == erroredAction:
				errored[ev.Package] = append(errored[ev.Package], ev.Output)
			case ev.Action == "output" && ev.OutputType == "frame" && ev.Output == "FAIL\n":
				framed[ev.Package] = true
			case ev.Action == "output" && ev.Package == observerPackage && observerNoResult(ev.Output):
				none = observerNone(ev.Output)
			case ev.Action == "pass" || ev.Action == "fail" || ev.Action == "skip":
				terminals[ev.Package]++
				ended[ev.Package] = ev.Action
				last[ev.Package] = ev.Action
			}
			continue
		}
		ran[ev.Package]++
		name := ev.Package + "." + ev.Test
		own := name == test
		if !own && !strings.HasPrefix(name, test+"/") {
			continue
		}
		pkg = ev.Package
		switch {
		case own && ev.Action == "fail":
			fails++
		case ev.Action == "output" && ev.OutputType == "error":
			out.WriteString(ev.Output)
		}
	}
	if pkg == "" && none != "" {
		return FailureWitness{}, testAbsent{test: test, none: none}
	}
	switch {
	case pkg == "":
		if name, first, ok := erroredCase(errored, test); ok {
			return FailureWitness{}, testErrored{test: test, name: name, first: first}
		}
		return FailureWitness{}, testAbsent{test: test, near: recordedParameters(stream, test), empty: emptyPackage(test, ran, last)}
	case fails == 0:
		return FailureWitness{}, fmt.Errorf("no Red witness: test %s did not fail", test)
	case fails > 1:
		return FailureWitness{}, fmt.Errorf("no Red witness: test %s failed more than once", test)
	case !framed[pkg] || terminals[pkg] != 1 || ended[pkg] != "fail":
		return FailureWitness{}, fmt.Errorf("no Red witness: the test binary of %s did not finish (a panic or an exit)", pkg)
	case strings.TrimSpace(out.String()) == "":
		return FailureWitness{}, fmt.Errorf("no Red witness: test %s failed with no assertion output", test)
	case out.Len() > MaxWitnessBytes:
		return FailureWitness{}, fmt.Errorf("no Red witness: a witness cannot hold the %d bytes of assertion output of %s (the bound is %d)", out.Len(), test, MaxWitnessBytes)
	}
	text := out.String()
	return FailureWitness{TestName: test, AssertionOutput: text, AssertionOutputDigest: digest([]byte(text))}, nil
}

// testAbsent is the witness error of a test absent from the stream: when the test's package (its file, for a
// profile) finished without a fail and ran no test, it says it collected 0 tests.
type testAbsent struct{ test, empty, none, near string }

func (e testAbsent) Error() string {
	if e.none != "" {
		return fmt.Sprintf("no Red witness: test %s did not run: %s", e.test, e.none)
	}
	if e.empty != "" {
		return fmt.Sprintf("no Red witness: test %s is absent from the stream (%s collected 0 tests)", e.test, e.empty)
	}
	if e.near != "" {
		return fmt.Sprintf("no Red witness: test %s is absent from the stream; a test method with that name has parameters (the run recorded %.512q), and a required test method takes none", e.test, e.near)
	}
	return fmt.Sprintf("no Red witness: test %s is absent from the stream", e.test)
}

// emptyPackage is test's package, the longest of the stream that names it, when it ended in pass or skip with no event
// of a test; else "".
func emptyPackage(test string, ran map[string]int, last map[string]string) string {
	pkg := ""
	for p := range last {
		if strings.HasPrefix(test, p+".") && len(p) > len(pkg) {
			pkg = p
		}
	}
	if pkg == "" || ran[pkg] != 0 || last[pkg] == "fail" {
		return ""
	}
	return pkg
}
