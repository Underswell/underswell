package tdd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"underswell/internal/openresult"
	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// The ledger kind and subject of the observer's result. The names stay as they were in the core:
// the ledger is append-only and its rows already carry them.
const (
	KindTestResult = "test-result"
	SubjectTest    = "test-tool/final"
)

// Product is the TDD product as the core runs it today: one role in a one-step workflow, the observer, the
// test-result kind and the exit-code gate. Each product sets its own Key. (checked) It declares its
// ecosystem, go, which the three-phase workflow made from it keeps.
func Product() product.Product {
	return product.Product{
		Name:      "tdd",
		Key:       "deckhand",
		Ecosystem: "go",
		StartStep: &product.StartStep{Command: "module-seed"}, // the pinned seed image carries /opt/uw/modseed
		Roles:     []product.Role{{Name: "developer"}},
		Input:     ExpectedInput(),
		Tools: []product.Tool{{
			Name: observerName, Argv: Command(), Timeout: Timeout, OutputCap: OutputCap,
			Kind: KindTestResult, Subject: SubjectTest, Result: observe,
		}},
		Kinds: []product.Kind{{Name: KindTestResult, Decode: func(raw json.RawMessage) error { _, err := Decode(raw); return err }, Agree: agree}, ManifestKind(), ExpectedBriefKind()},
		Gates: []product.Gate{{Name: "exit-zero", Kind: KindTestResult, Judge: noSpaceFirst(crossTargetFirst(exitZero))}},
		Workflow: []product.Step{{
			Role: "developer", Tools: []string{"observer"}, Gates: []string{"exit-zero"}, StartTree: true, SetGates: []string{GateExpectedFiles},
			Inputs: []string{product.InputInstruction},
			Writes: []string{writepaths.All}, // the whole worktree: argv of steps 1 to 3 unchanged
		}},
		StartTree: StartManifest(), FinalTree: FinalManifest(),
		Brief: ExpectedFilesBrief(), SetGates: []product.SetGate{ExpectedFilesGate()},
		Remote: Remote(), ToolTmp: GoToolTmp, // The Go observer's /tmp
	}
}

// Payload is the Go type of a test-result entry: exactly the fields of Result.Payload.
type Payload struct {
	// The parts of the skipped tests; a run that skips nothing and every older row have no key.
	Skips *SkipSet
	// The checks that were not run, in words; a run that leaves none out has no key.
	Unchecked []string
	// Open mode: the judge's own result; only a run of tdd-open has the key.
	Open *openresult.Result `json:"open,omitempty"`

	Command        []string `json:"command"`
	Commit         string   `json:"commit"`
	ExitCode       int      `json:"exit_code"`
	OutputDigest   string   `json:"output_digest"`
	OutputBytes    int64    `json:"output_bytes"`
	KeptBytes      int64    `json:"kept_bytes"`
	StderrDigest   string   `json:"stderr_digest"`
	StderrBytes    int64    `json:"stderr_bytes"`
	Passed         []string `json:"passed"`
	Failed         []string `json:"failed"`
	Skipped        []string `json:"skipped"`
	FailedPackages []string `json:"failed_packages"`
	DurationMS     int64    `json:"duration_ms"`
	TimedOut       bool     `json:"timed_out"`
	Truncated      bool     `json:"truncated"`
	// Since pin 2. A row of pin 1 has none of them: it decodes with ObserverPin 0, OutputCap 0 and
	// OwnerLimits nil, and stays as it was.
	ObserverPin int      `json:"observer_pin"`
	OutputCap   int      `json:"output_cap"`
	OwnerLimits []string `json:"owner_limits"`
	// Since pin 3: the configured /tmp tmpfs limit of the container the run was made in, not a
	// measured use. A row of pin 2 or 1 decodes with 0.
	TmpfsLimitBytes int `json:"tmpfs_limit_bytes"`
	// Since pin 4 (D1 stage 1): the configured limit of the data tmpfs of the same container, beside
	// TmpfsLimitBytes; also a limit, never a measured use. A row of pin 3, 2 or 1 decodes with 0.
	DataTmpfsLimitBytes int `json:"data_tmpfs_limit_bytes"`
	// A failed run's excerpt of its kept output (checkExcerpt) and whether selected text was left out. A passing run and
	// every older row have neither: they decode with "" and false.
	FailureExcerpt          string `json:"failure_excerpt,omitempty"`
	FailureExcerptTruncated bool   `json:"failure_excerpt_truncated,omitempty"`
	// The measured environment of a remote run. A Linux row never has the key, so it decodes with ""; a row that has the
	// key must hold a sha256 digest.
	EnvironmentDigest string `json:"environment_digest,omitempty"`
}

// Decode reads a test-result payload strictly: one JSON object, no unknown field, nothing after
// it, a commit digest, and a failure excerpt that checkExcerpt accepts.
func Decode(raw json.RawMessage) (Payload, error) { return decodeResult(raw, false) }

// decodeOpen is Decode for a result of tdd-open, the one workflow whose results have the key "open".
func decodeOpen(raw json.RawMessage) (Payload, error) { return decodeResult(raw, true) }

func decodeResult(raw json.RawMessage, open bool) (Payload, error) {
	var p Payload
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&p); err != nil {
		return Payload{}, fmt.Errorf("%s: %w", KindTestResult, err)
	}
	var trailing json.RawMessage
	if err := d.Decode(&trailing); err != io.EOF {
		return Payload{}, fmt.Errorf("%s: data after the payload", KindTestResult)
	}
	if !commitPattern.MatchString(p.Commit) {
		return Payload{}, errors.New(KindTestResult + ": the payload names no commit digest")
	}
	if err := checkExcerpt(p.FailureExcerpt); err != nil {
		return Payload{}, fmt.Errorf("%s: %w", KindTestResult, err)
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(raw, &keys) // the decoder above has read raw as one object
	for key := range keys {        // the decoder matches a key to a field whatever its case
		if !open && strings.EqualFold(key, "open") {
			return Payload{}, fmt.Errorf("%s: json: unknown field %q", KindTestResult, key)
		}
	}
	if _, has := keys["environment_digest"]; has && !digestPattern.MatchString(p.EnvironmentDigest) {
		return Payload{}, fmt.Errorf("%s: the environment digest %q is not a sha256 digest", KindTestResult, p.EnvironmentDigest)
	}
	return p, nil
}

// The most of the kept standard error and of the untested standard output a reason quotes.
const (
	quoteBytes = 400
	quoteLines = 10
)

// exitZero is the gate, condition c: only exit code 0, in time, with no stream truncated (truncation never passes), is
// a success. Its reason names the failing tests, the failed packages, and, when no test name is known, the end of the
// kept standard error (the reasons of step 1) and the last lines of the standard output no test owns, after "; stdout:
// ". The lines that report passing packages ("ok" or "?" then a space or a tab) are left out of that quote. A failed
// run that hit OwnerLimitNoSpace gets noSpaceReason instead, on every product's exit-zero.
func exitZero(ev product.Evidence) product.Judgment {
	p, err := Decode(ev.Payload)
	if err != nil {
		return product.Judgment{Reason: err.Error()}
	}
	if noSpaceHit(p) {
		return product.Judgment{Reason: noSpaceReason(p)}
	}
	if p.ExitCode == 0 && !p.TimedOut && !p.Truncated {
		return product.Judgment{Passed: true}
	}
	if p.ExitCode == 0 && !p.TimedOut {
		return product.Judgment{Reason: fmt.Sprintf("the product tests' output was truncated at the cap of %d MiB per stream (stdout %d bytes, stderr %d bytes); truncation never passes", OutputCap>>20, p.OutputBytes, p.StderrBytes)}
	}
	if p.TimedOut {
		return product.Judgment{Reason: fmt.Sprintf("the product tests timed out after %v and were killed", Timeout)}
	}
	reason := fmt.Sprintf("the product tests failed (exit code %d)", p.ExitCode)
	if len(p.Failed) > 0 {
		reason += ": failing tests " + strings.Join(p.Failed, ", ")
	}
	if len(p.FailedPackages) > 0 {
		reason += "; failed packages " + strings.Join(p.FailedPackages, ", ")
	}
	if len(p.Failed) > 0 {
		return product.Judgment{Reason: reason}
	}
	d := detailOf(ev.Detail)
	if tail := strings.TrimSpace(d.Stderr); tail != "" {
		reason += ": " + tail[max(0, len(tail)-quoteBytes):]
	}
	var untested []string
	for _, line := range d.Stdout {
		if strings.HasPrefix(line, "ok ") || strings.HasPrefix(line, "ok\t") || strings.HasPrefix(line, "? ") || strings.HasPrefix(line, "?\t") {
			continue
		}
		untested = append(untested, line)
	}
	if lines := untested[max(0, len(untested)-quoteLines):]; len(lines) > 0 {
		quote := strings.Join(lines, " | ")
		reason += "; stdout: " + quote[max(0, len(quote)-quoteBytes):]
	}
	return product.Judgment{Reason: reason}
}
