package tdd

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/openresult"
	"underswell/internal/product"
	"underswell/internal/sandbox"
)

// The open judge: the one command of tdd-open (products/approved-commands.tsv, observer-open).
const (
	openObserverName = "observer-open"
	openJudge        = sandbox.OpenBinDir + "/uw-open-judge"
)

// observeOpen records one run of the judge. Exit 0 with a Result is a judgment; any other exit means Underswell could
// not judge, and the gates say so from the record.
func observeOpen(commit string, res sandbox.ExecResult) (product.Output, error) {
	r := Result{Command: []string{openJudge}, Commit: commit, ExitCode: res.ExitCode, OutputDigest: digest(res.Stdout),
		OutputBytes: res.StdoutTotal, KeptBytes: int64(len(res.Stdout)), StderrDigest: digest(res.Stderr), StderrBytes: res.StderrTotal,
		Stderr: res.Stderr, Duration: res.Duration, TimedOut: res.TimedOut, Truncated: res.StdoutTotal > int64(len(res.Stdout))}
	if !r.TimedOut && !r.Truncated && r.ExitCode == 0 {
		var o openresult.Result
		if err := json.Unmarshal(res.Stdout, &o); err != nil {
			return product.Output{}, fmt.Errorf("the judge's result does not decode: %w", err)
		}
		name := o.Test.File + "::" + o.Test.Name
		r.Open, r.Failed = &o, slices.Clone(o.Broken)
		// A project that was not set up, or a test that was only marked skipped, says nothing of the new test.
		switch {
		case o.Seen == "skipped" || slices.ContainsFunc(o.Setup, func(s openresult.Run) bool { return s.Exit != 0 }):
		case o.One.Exit != 0 || o.Seen == "failed":
			r.Failed = append(r.Failed, name)
		default:
			r.Passed = []string{name}
		}
	}
	raw, err := r.payloadIn("")
	return product.Output{Payload: raw, Detail: string(res.Stderr)}, err
}

// openWitness is the Red witness of the named test: the end of its command's output.
func openWitness(o openresult.Result, test string) FailureWitness {
	out := strings.ToValidUTF8(o.One.Output, "?")
	if len(out) > MaxWitnessBytes {
		out = strings.ToValidUTF8(out[len(out)-MaxWitnessBytes:], "")
	}
	if out == "" {
		out = fmt.Sprintf("exit status %d without output", o.One.Exit)
	}
	return FailureWitness{TestName: test, AssertionOutput: out, AssertionOutputDigest: digest([]byte(out))}
}

// openEnv is what the judge is told. The engine gives the task's input and {"step","base"}; the verifier gives no input
// and the recorded payload, and no base: its run takes no look at the commit before the change.
func openEnv(input, recorded json.RawMessage) []string {
	var test, phase, base string
	if input != nil {
		in, err := DecodeOpenInput(input)
		var at struct {
			Step int
			Base string
		}
		if err != nil || json.Unmarshal(recorded, &at) != nil {
			return nil
		}
		test, phase, base = in.RequiredTest, "green", at.Base
		if at.Step == Analyst.Ordinal() {
			phase = "red"
		}
	} else {
		p, err := decodeOpen(recorded)
		if err != nil || p.Open == nil {
			return nil
		}
		test, phase = p.Open.Test.File+"::"+p.Open.Test.Name, p.Open.Phase
	}
	env := []string{"UW_OPEN_TEST=" + test, "UW_OPEN_PHASE=" + phase}
	if base != "" {
		env = append(env, "UW_OPEN_BASE="+base)
	}
	return env
}
