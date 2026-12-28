// Package tdd is the TDD product: the observer, which runs the project's tests on an attempt's
// final commit, the test-result evidence kind it is recorded as, and the gate that only exit code 0
// in time is a success. The engine runs the observer in the attempt's sandbox through the sandbox's
// bounded exec path, with the core's fixed environment (product.Env); nothing of the agent reaches
// it: it is not an MCP tool, and its arguments are not parameters.
package tdd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"time"

	"underswell/internal/product"
	"underswell/internal/sandbox"
)

const (
	// Timeout bounds a run; a run that passes it is killed and recorded as timed out. Measured on
	// workstation with the step 1 fixture (docs/findings/2026-11-09-c4-test-tool.md): a cold run
	// (empty GOCACHE, which is every attempt: the cache is on the sandbox's tmpfs) takes 15.1 s, a
	// warm one 0.49 s. The owner's a79 pair ran this repository's suite cold in 187.7 s, 62% of the
	// 300 s of pin 2; pin 3 sets 600 s. The engine's VerifyTimeout and the e2e attempt cap leave room
	// for it.
	Timeout = 600 * time.Second

	// TimeoutOwnerMark is half of the timeout: a run past it is named in the evidence's owner_limits
	// ("duration"), and the limit goes back to the owner with the number. It is not a failure, and no
	// agent raises the timeout.
	TimeoutOwnerMark = Timeout / 2

	// OutputCap is the most kept of each of stdout and stderr; the totals stay exact. A stream over it
	// is truncated, and truncation never passes. 16 MiB per stream (amending the 4 MiB): the gate's run
	// wrote 3,750,094 bytes, 89% of 4 MiB.
	OutputCap = 16 << 20

	// OutputOwnerMark is half of the cap: a stream past it is named in the evidence's owner_limits,
	// and the limit goes back to the owner. It is not a failure.
	OutputOwnerMark = OutputCap / 2

	// PinVersion is the observer pin's version, recorded in every result (observer_pin). Pin 1 was the 1 MiB cap; its rows
	// carry no pin and stay as they were. Pin 2 is the 4 MiB cap. Pin 3 is the 600 s timeout and the 768 MiB tmpfs
	// (tmpfs_limit_bytes); pin 4 adds the data tmpfs limit of D1 (data_tmpfs_limit_bytes); an older row has no such field.
	// Any change to the command, the environment, the timeout, the cap or a tmpfs limit is a new version. Pin 5 is the 16
	// MiB cap; 6 the git copy; 7 the UTF-8 character type.
	PinVersion = 7
)

// command is the approved command "observer": go test through uw-test-observer gotest on a git copy.
var command = append(append([]string{"/usr/local/bin/uw-test-observer", "gotest", "-C", ".", GitCopyTo}, gitSteps...),
	"--step=test:5", "/usr/local/go/bin/go", "test", "-json", "-count=1", "./...")

// Command is a copy of the fixed command.
func Command() []string { return slices.Clone(command) }

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// result is what the run res of the command on commit gave. The caller (the engine) has already
// checked the worktree to be exactly commit. A run that fails its tests, times out or exits with
// any code is a Result; an error means the run cannot be recorded. Exit code 0 on a whole stream
// (not truncated) with a package that started and did not end is product.ErrIncompleteRun: it is no
// result.
func result(commit string, res sandbox.ExecResult) (Result, error) {
	if !commitPattern.MatchString(commit) {
		return Result{}, fmt.Errorf("tdd: %q is not a 40-character commit digest", commit)
	}
	r := Result{
		Command: Command(), Commit: commit, ExitCode: res.ExitCode, TimedOut: res.TimedOut, Duration: res.Duration,
		OutputDigest: digest(res.Stdout), OutputBytes: res.StdoutTotal, KeptBytes: int64(len(res.Stdout)),
		StderrDigest: digest(res.Stderr), StderrBytes: res.StderrTotal,
		Truncated:   res.StdoutTotal > int64(len(res.Stdout)) || res.StderrTotal > int64(len(res.Stderr)),
		Stderr:      res.Stderr,
		OwnerLimits: ownerLimits(res),
	}
	// Exit 0 on a stream with a package that never ended is a stopped exec client, not a run.
	if p := incomplete(res.Stdout); p != "" && res.ExitCode == 0 && !res.TimedOut && !r.Truncated {
		return Result{}, fmt.Errorf("tdd: %w: exit code 0, but package %s started and did not end", product.ErrIncompleteRun, p)
	}
	r.Passed, r.Failed, r.Skipped, r.FailedPackages = parse(res.Stdout)
	r.Skips = parseSkips(res.Stdout)
	r.Unchecked = uncheckedIn(res.Stdout)
	if failedRun(r) { // A failed run's excerpt, data only
		x := failureExcerpt(res.Stdout, res.Stderr, r.Failed)
		r.Excerpt = &x
	}
	return r, nil
}

// observeIn is an observer tool's Result function with the /tmp of toolTmp: the payload of its ledger entry, and its
// detail (kept standard error and untested standard output) that the gate may quote.
func observeIn(commit string, res sandbox.ExecResult, toolTmp string) (product.Output, error) {
	r, err := result(commit, res)
	if err != nil {
		return product.Output{}, err
	}
	raw, err := r.payloadIn(toolTmp)
	if err != nil {
		return product.Output{}, fmt.Errorf("tdd: payload: %w", err)
	}
	d, err := json.Marshal(detail{Stderr: string(r.Stderr), Stdout: untested(res.Stdout)})
	if err != nil {
		return product.Output{}, fmt.Errorf("tdd: detail: %w", err)
	}
	return product.Output{Payload: raw, Detail: string(d)}, nil
}

// detail is the observer's Detail (never stored): its kept standard error, and the lines of its
// kept standard output that no test owns, for the gate's reason.
type detail struct {
	Stderr string   `json:"stderr"`
	Stdout []string `json:"stdout"`
}

// detailOf reads a Detail; text that is not the observer's detail is taken as standard error.
func detailOf(s string) detail {
	var d detail
	if json.Unmarshal([]byte(s), &d) != nil {
		return detail{Stderr: s}
	}
	return d
}

// ownerLimits names each stream the command wrote more than OutputOwnerMark bytes of, stdout
// first, then "duration" for a run past half the configured timeout (TimeoutOwnerMark at the default), then
// OwnerLimitNoSpace for a run whose kept output says there was no space left; never nil.
func ownerLimits(res sandbox.ExecResult) []string {
	limits := []string{}
	if res.StdoutTotal > OutputOwnerMark {
		limits = append(limits, "stdout")
	}
	if res.StderrTotal > OutputOwnerMark {
		limits = append(limits, "stderr")
	}
	if res.Duration > max(Timeout, sandbox.ToolLimits().ToolTimeout)/2 { // read against the configured timeout
		limits = append(limits, "duration")
	}
	if noSpaceIn(res) {
		limits = append(limits, OwnerLimitNoSpace)
	}
	return limits
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Result is the test result evidence of row 10 (the payload of the ledger entry).
type Result struct {
	Command  []string
	Commit   string // the commit digest the run was made against
	ExitCode int

	OutputDigest string // sha256 of the kept standard output (the `go test -json` stream)
	OutputBytes  int64  // what the command wrote to standard output, kept or not
	KeptBytes    int64
	StderrDigest string
	StderrBytes  int64
	Stderr       []byte // the kept standard error; not part of the payload, for the attempt's reason

	Truncated, TimedOut bool
	Passed, Failed      []string // "package.Test", from the -json events
	Skipped             []string
	Skips               *SkipSet // the records of Skipped; nil when it is empty
	Unchecked           []string // the checks that were not run (NoViteBuild)
	FailedPackages      []string // packages that failed without a failing test (a build failure)
	OwnerLimits         []string // "stdout", "stderr": each stream past OutputOwnerMark; "duration": past TimeoutOwnerMark
	Duration            time.Duration
	Excerpt             *Excerpt // a failed run's (failedRun) failure_excerpt; nil for a passing run

	Open any // the open judge's result; nil for every other observer

	EnvironmentDigest string // a remote run's measured environment; "" on Linux, and the payload then has no such key
}

// Payload is the JSON of the ledger entry, with the installation's /tmp. Lists are never null; a failed run adds
// failure_excerpt and failure_excerpt_truncated.
func (r Result) Payload() ([]byte, error) { return r.payloadIn("") }

// payloadIn is Payload with the /tmp of toolTmp (sandbox.ToolTmpfsFor), the one its container had.
func (r Result) payloadIn(toolTmp string) ([]byte, error) {
	tmpfs, err := sandbox.ToolTmpfsFor(toolTmp)
	if err != nil {
		return nil, err
	}
	m := map[string]any{
		"command": r.Command, "commit": r.Commit, "exit_code": r.ExitCode,
		"output_digest": r.OutputDigest, "output_bytes": r.OutputBytes, "kept_bytes": r.KeptBytes,
		"stderr_digest": r.StderrDigest, "stderr_bytes": r.StderrBytes,
		"passed": nonNil(r.Passed), "failed": nonNil(r.Failed), "skipped": nonNil(r.Skipped), "failed_packages": nonNil(r.FailedPackages),
		"duration_ms": r.Duration.Milliseconds(), "timed_out": r.TimedOut, "truncated": r.Truncated,
		"observer_pin": PinVersion, "output_cap": OutputCap, "owner_limits": nonNil(r.OwnerLimits),
		"tmpfs_limit_bytes": tmpfs, "data_tmpfs_limit_bytes": sandbox.DataTmpfsBytes, // 319: the value used
	}
	if r.Open != nil {
		m["open"] = r.Open
	}
	if r.EnvironmentDigest != "" {
		m["environment_digest"] = r.EnvironmentDigest
	}
	if r.Skips != nil { // Only a run that skips has the key
		m["skips"] = r.Skips
	}
	if r.Unchecked != nil { // Only a run that left a check out has the key
		m["unchecked"] = r.Unchecked
	}
	if r.Excerpt != nil { // Only a failed run has the two keys
		m["failure_excerpt"], m["failure_excerpt_truncated"] = r.Excerpt.Text, r.Excerpt.Truncated
	}
	return json.Marshal(m)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// AngularPinVersion is the pin version of the Angular observer, observer-angular; Go has its own PinVersion.
const AngularPinVersion = 5 // 5: the UTF-8 character type; 2: uw-test-observer vitest on a writable copy that answers git; 3:
// Vitest with --update=none; 4: "ng test" for a project of the Angular CLI

// ResultFunc is the type of an observer tool's Result function (product.Tool.Result).
type ResultFunc = func(string, sandbox.ExecResult) (product.Output, error)

// ResultFor is the Result function of an observer tool that runs argv and records pin as its observer_pin. N3R: an
// observer tool's result records its own command and pin version. (checked)
func ResultFor(argv []string, pin int) ResultFunc {
	argv = slices.Clone(argv)
	return func(commit string, res sandbox.ExecResult) (product.Output, error) {
		out, err := observeIn(commit, res, "")
		if err != nil {
			return product.Output{}, err
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(out.Payload, &payload); err != nil {
			return product.Output{}, fmt.Errorf("tdd: payload: %w", err)
		}
		payload["command"], err = json.Marshal(argv)
		if err != nil {
			return product.Output{}, fmt.Errorf("tdd: command: %w", err)
		}
		payload["observer_pin"] = json.RawMessage(fmt.Sprintf("%d", pin))
		out.Payload, err = json.Marshal(payload)
		if err != nil {
			return product.Output{}, fmt.Errorf("tdd: payload: %w", err)
		}
		return out, nil
	}
}
