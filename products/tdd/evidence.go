package tdd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/writepaths"
)

// The TDD workflow's evidence kinds: strict, versioned Go values. The engine appends them through
// the one evidence constructor; the settled read adapter decodes them for the pure gates.
// References are embedded values and bind digest and revision; an attempt ID keeps them from
// matching another task's entries.
const (
	KindObserverPin      = "tdd-observer-pin"
	KindPhaseInput       = "tdd-phase-input"
	KindProtectedTests   = "tdd-protected-tests"
	KindPhaseObservation = "tdd-phase-observation"

	// kindSnapshot is the core's candidate-snapshot kind (row 31), which an observation names.
	kindSnapshot = "candidate-snapshot"
)

// EvidenceVersion is the one supported version of every kind above.
const EvidenceVersion = 1

// The bounds of a decoded value (oversized collections are refused). A manifest lists every
// protected file of a candidate; a list (argv, environment, tests, paths) is a task's handful.
// MaxWitnessBytes is the most of a test's assertion output a witness holds: far below the
// observer's cap, so a witness that does not fit is a failure to collect, never a cut.
const (
	MaxManifestEntries = 20000
	MaxListEntries     = 1000
	MaxNameBytes       = 1024
	MaxWitnessBytes    = 64 << 10
)

// Phase is the closed set of agent phases, in workflow order.
type Phase string

const (
	Analyst    Phase = "analyst"
	Developer  Phase = "developer"
	Refactorer Phase = "refactorer"
)

var phases = []Phase{Analyst, Developer, Refactorer}

// Ordinal is the phase's position in the workflow, from 1; 0 for a value that is not a phase.
func (p Phase) Ordinal() int {
	for i, q := range phases {
		if p == q {
			return i + 1
		}
	}
	return 0
}

// The git modes a manifest entry may have: the snapshot's (regular, executable, symlink).
const (
	ModeFile    = "100644"
	ModeExec    = "100755"
	ModeSymlink = "120000"
	ModeGitlink = "160000" // a submodule: its content digest is of its commit id
)

// EvidenceRef names one ledger entry: its attempt, kind, subject, content digest and revision.
type EvidenceRef struct {
	AttemptID string `json:"attempt_id"`
	Kind      string `json:"kind"`
	Subject   string `json:"subject"`
	Digest    string `json:"digest"`
	Revision  int64  `json:"revision"`
}

// PredecessorRef names an earlier phase of the same task: its observation, and its passing
// immutable verdict by attempt, revision (always 1) and bound evidence and snapshot digests.
type PredecessorRef struct {
	Phase                 Phase       `json:"phase"`
	Observation           EvidenceRef `json:"observation"`
	VerdictAttemptID      string      `json:"verdict_attempt_id"`
	VerdictRevision       int64       `json:"verdict_revision"`
	VerdictEvidenceDigest string      `json:"verdict_evidence_digest"`
	VerdictSnapshotDigest string      `json:"verdict_snapshot_digest"`
}

// ObserverPin is what the observer is, fixed by the engine before the first agent: the owner's
// command name and argv, the core environment, the timeout, both caps, the sandbox image and
// the product build identity. Candidate commits are not part of it.
type ObserverPin struct {
	Version            int      `json:"version"`
	Command            string   `json:"command"`
	Argv               []string `json:"argv"`
	Env                []string `json:"env"`
	TimeoutMS          int64    `json:"timeout_ms"`
	StdoutCap          int      `json:"stdout_cap"`
	StderrCap          int      `json:"stderr_cap"`
	ImageDigest        string   `json:"image_digest,omitempty"`
	ProductBuildDigest string   `json:"product_build_digest"`
	// The remote form has no image: the approved environment row and three digests.
	EnvironmentRow    string `json:"environment_row,omitempty"`
	IdentityDigest    string `json:"identity_digest,omitempty"`
	EnvironmentDigest string `json:"environment_digest,omitempty"`
	CommandDigest     string `json:"command_digest,omitempty"`
}

// PhaseInput is what a phase is given, fixed before its agent starts: the workflow and its
// revision, the phase, its starting commit, the pin, every earlier phase in order, the Analyst's
// protected manifest (from Developer on), and the task-fixed values: the named test, the
// baseline tests, the Analyst's test paths and the implementation allowlist.
type PhaseInput struct {
	Version           int              `json:"version"`
	Workflow          string           `json:"workflow"`
	WorkflowRevision  int              `json:"workflow_revision"`
	Phase             Phase            `json:"phase"`
	BaseCommit        string           `json:"base_commit"`
	Observer          EvidenceRef      `json:"observer"`
	Predecessors      []PredecessorRef `json:"predecessors"`
	ProtectedManifest *EvidenceRef     `json:"protected_manifest"`
	RequiredTest      string           `json:"required_test"`
	BaselineTests     []string         `json:"baseline_tests"`
	TestPaths         []string         `json:"test_paths"`
	Implementation    []string         `json:"implementation"`
}

// ProtectedTests is the manifest of a candidate's protected files, bound to its commit and its
// snapshot's content digest: every path outside the implementation allowlist, with its mode,
// content digest (of a symlink: of its target string) and symlink target, sorted by path.
type ProtectedTests struct {
	Version        int             `json:"version"`
	Commit         string          `json:"commit"`
	SnapshotDigest string          `json:"snapshot_digest"`
	Entries        []ManifestEntry `json:"entries"`
}

// ManifestEntry is one protected file.
type ManifestEntry struct {
	Path          string `json:"path"`
	Mode          string `json:"mode"`
	ContentDigest string `json:"content_digest"`
	SymlinkTarget string `json:"symlink_target,omitempty"`
}

// PhaseObservation is the trusted collector's record of a phase: its input, the pin, the
// observer's result, the candidate snapshot, the candidate's manifest, and for the Analyst the
// named failure witness.
type PhaseObservation struct {
	Version           int             `json:"version"`
	Phase             Phase           `json:"phase"`
	PhaseInput        EvidenceRef     `json:"phase_input"`
	Observer          EvidenceRef     `json:"observer"`
	Result            EvidenceRef     `json:"result"`
	CandidateSnapshot EvidenceRef     `json:"candidate_snapshot"`
	Manifest          EvidenceRef     `json:"manifest"`
	Witness           *FailureWitness `json:"witness"`
}

// FailureWitness is the named test's assertion output, from the JSON test stream, and its digest.
type FailureWitness struct {
	TestName              string `json:"test_name"`
	AssertionOutput       string `json:"assertion_output"`
	AssertionOutputDigest string `json:"assertion_output_digest"`
}

var (
	digestPattern  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	attemptPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// testPattern is a test name as the observer records it: "<package>.Test<Name>", the package
	// an import path and the name a Go identifier (a subtest has its own "/" parts).
	testPattern = regexp.MustCompile(`^[^\s.][^\s]*\.Test[^\s]*$`)
)

// problems collects what is wrong with a value, so a refusal names every fault.
type problems []string

func (ps *problems) add(format string, args ...any) { *ps = append(*ps, fmt.Sprintf(format, args...)) }

func (ps problems) err() error {
	if len(ps) == 0 {
		return nil
	}
	return errors.New(strings.Join(ps, "; "))
}

func (ps *problems) version(v int) {
	if v != EvidenceVersion {
		ps.add("unsupported version %d (supported: %d)", v, EvidenceVersion)
	}
}

func (ps *problems) digest(name, d string) {
	if !digestPattern.MatchString(d) {
		ps.add("%s %q is not a sha256 digest", name, d)
	}
}

func (ps *problems) commit(name, c string) {
	if !commitPattern.MatchString(c) {
		ps.add("%s %q is not a 40-character commit digest", name, c)
	}
}

func (ps *problems) attempt(name, id string) {
	if !attemptPattern.MatchString(id) {
		ps.add("%s %q is not an attempt id", name, id)
	}
}

// list checks a required list: present (not null), at most MaxListEntries, every item set.
func (ps *problems) list(name string, l []string, required bool) {
	switch {
	case l == nil:
		ps.add("%s is missing", name)
	case required && len(l) == 0:
		ps.add("%s is empty", name)
	case len(l) > MaxListEntries:
		ps.add("%s has %d entries, the bound is %d", name, len(l), MaxListEntries)
	}
	for _, s := range l {
		if s == "" || len(s) > MaxNameBytes {
			ps.add("%s has an empty entry or one over %d bytes", name, MaxNameBytes)
			return
		}
	}
}

// sortedUnique checks that a list is sorted and has no entry twice.
func (ps *problems) sortedUnique(name string, l []string) {
	for i := 1; i < len(l); i++ {
		if l[i-1] >= l[i] {
			ps.add("%s is not sorted or repeats %q", name, l[i])
			return
		}
	}
}

// paths checks a task-fixed path list: required, sorted, unique, each a valid write-path entry
// (relative, no "..", ".", ".git" or empty component, no "*").
func (ps *problems) paths(name string, l []string) {
	ps.list(name, l, true)
	ps.sortedUnique(name, l)
	if len(l) > 0 && slices.Contains(l, writepaths.All) {
		ps.add("%s may not be the whole worktree", name)
		return
	}
	if len(l) > 0 && len(l) <= MaxListEntries {
		if err := writepaths.Check(l); err != nil {
			ps.add("%s: %v", name, err)
		}
	}
}

func (ps *problems) ref(name string, r EvidenceRef, kind string) {
	ps.attempt(name+" attempt", r.AttemptID)
	if r.Kind != kind {
		ps.add("%s is of kind %q, not %q", name, r.Kind, kind)
	}
	if r.Subject == "" || len(r.Subject) > MaxNameBytes {
		ps.add("%s has no subject", name)
	}
	ps.digest(name+" digest", r.Digest)
	if r.Revision < 1 {
		ps.add("%s has revision %d", name, r.Revision)
	}
}

func (p ObserverPin) validate() error {
	var ps problems
	ps.version(p.Version)
	if p.Command == "" || len(p.Command) > MaxNameBytes {
		ps.add("no command name")
	}
	ps.list("argv", p.Argv, true)
	ps.list("env", p.Env, true)
	if p.TimeoutMS <= 0 {
		ps.add("no timeout")
	}
	if p.StdoutCap <= 0 || p.StderrCap <= 0 {
		ps.add("no output cap (stdout %d, stderr %d)", p.StdoutCap, p.StderrCap)
	}
	switch remote := p.EnvironmentRow != "" || p.IdentityDigest != "" || p.EnvironmentDigest != "" || p.CommandDigest != ""; {
	case remote && p.ImageDigest != "":
		ps.add("an image digest and an environment row in one pin")
	case remote:
		if len(p.EnvironmentRow) > MaxNameBytes || p.EnvironmentRow == "" {
			ps.add("no environment row")
		}
		ps.digest("identity digest", p.IdentityDigest)
		ps.digest("environment digest", p.EnvironmentDigest)
		ps.digest("command digest", p.CommandDigest)
	default:
		ps.digest("image digest", p.ImageDigest)
	}
	ps.digest("product build digest", p.ProductBuildDigest)
	return ps.err()
}

func (in PhaseInput) validate() error { return in.validateAs(false) }

// validateAs checks the input of the open workflow or, open false, of every other.
func (in PhaseInput) validateAs(open bool) error {
	var ps problems
	ps.version(in.Version)
	if in.Workflow == "" || len(in.Workflow) > MaxNameBytes {
		ps.add("no workflow")
	}
	if in.WorkflowRevision < 1 {
		ps.add("workflow revision %d", in.WorkflowRevision)
	}
	ord := in.Phase.Ordinal()
	if ord == 0 {
		ps.add("unknown phase %q", in.Phase)
	}
	ps.commit("base commit", in.BaseCommit)
	ps.ref("observer", in.Observer, KindObserverPin)
	switch {
	case in.Predecessors == nil:
		ps.add("predecessors is missing")
	case ord == 0:
		// refused above; with no known phase there is no table to check the references against
	case len(in.Predecessors) != ord-1:
		ps.add("phase %s has %d predecessors, not %d", in.Phase, len(in.Predecessors), ord-1)
	default:
		for i, pr := range in.Predecessors {
			pr.check(&ps, phases[i])
		}
	}
	switch {
	case ord == 1 && in.ProtectedManifest != nil:
		ps.add("the analyst phase has no protected manifest yet")
	case ord > 1 && in.ProtectedManifest == nil:
		ps.add("phase %s has no protected manifest", in.Phase)
	case in.ProtectedManifest != nil:
		ps.ref("protected manifest", *in.ProtectedManifest, KindProtectedTests)
	}
	if open { // the open form: the test's file alone
		t, ok := openTest(in.RequiredTest)
		if !ok || len(in.RequiredTest) > MaxNameBytes || len(in.BaselineTests) != 0 || len(in.Implementation) != 0 || !slices.Equal(in.TestPaths, []string{t.File}) {
			ps.add("an open test is path/of/test::name, with no baseline tests, its own file as the test path and no implementation")
		}
	} else {
		Input{RequiredTest: in.RequiredTest, BaselineTests: in.BaselineTests,
			TestPaths: in.TestPaths, Implementation: in.Implementation}.check(&ps)
	}
	return ps.err()
}

// overlap reports whether two write-path entries share a path: equal, or one a directory prefix
// the other lies under (at a "/" boundary, as the tool server matches them).
func overlap(a, b string) bool {
	return writepaths.Allows([]string{a}, b) || writepaths.Allows([]string{b}, a)
}

// check checks one predecessor reference, which must be of phase want.
func (pr PredecessorRef) check(ps *problems, want Phase) {
	if pr.Phase != want {
		ps.add("predecessor %q where %q is due", pr.Phase, want)
	}
	ps.ref("predecessor observation", pr.Observation, KindPhaseObservation)
	ps.attempt("predecessor verdict attempt", pr.VerdictAttemptID)
	if pr.VerdictRevision != 1 {
		ps.add("predecessor verdict revision %d (a verdict has revision 1)", pr.VerdictRevision)
	}
	ps.digest("predecessor verdict evidence digest", pr.VerdictEvidenceDigest)
	ps.digest("predecessor verdict snapshot digest", pr.VerdictSnapshotDigest)
}

func (m ProtectedTests) validate() error {
	var ps problems
	ps.version(m.Version)
	ps.commit("commit", m.Commit)
	ps.digest("snapshot digest", m.SnapshotDigest)
	switch {
	case m.Entries == nil:
		ps.add("entries is missing")
	case len(m.Entries) > MaxManifestEntries:
		ps.add("%d entries, the bound is %d", len(m.Entries), MaxManifestEntries)
	default:
		for i, e := range m.Entries {
			if i > 0 && m.Entries[i-1].Path >= e.Path {
				ps.add("entries are not sorted by path or repeat %q", e.Path)
			}
			e.check(&ps)
			if len(ps) > 10 {
				break
			}
		}
	}
	return ps.err()
}

func (e ManifestEntry) check(ps *problems) {
	if e.Path == "" || strings.HasSuffix(e.Path, "/") || len(e.Path) > MaxNameBytes {
		ps.add("manifest path %q is not a file path", e.Path)
	} else if err := writepaths.Check([]string{e.Path}); err != nil || e.Path == writepaths.All {
		ps.add("manifest path %q is unsafe", e.Path)
	}
	ps.digest("content digest of "+e.Path, e.ContentDigest)
	switch e.Mode {
	case ModeFile, ModeExec:
		if e.SymlinkTarget != "" {
			ps.add("%s is a file with a symlink target", e.Path)
		}
	case ModeGitlink:
		if e.SymlinkTarget != "" {
			ps.add("%s is a submodule with a symlink target", e.Path)
		}
	case ModeSymlink:
		if e.SymlinkTarget == "" || len(e.SymlinkTarget) > MaxNameBytes {
			ps.add("symlink %s has no target", e.Path)
		} else if digest([]byte(e.SymlinkTarget)) != e.ContentDigest {
			ps.add("symlink %s: its content digest is not its target's", e.Path)
		}
	default:
		ps.add("%s has mode %q", e.Path, e.Mode)
	}
}

func (o PhaseObservation) validate() error { return o.validateAs(false) }

func (o PhaseObservation) validateAs(open bool) error {
	var ps problems
	ps.version(o.Version)
	if o.Phase.Ordinal() == 0 {
		ps.add("unknown phase %q", o.Phase)
	}
	ps.ref("phase input", o.PhaseInput, KindPhaseInput)
	ps.ref("observer", o.Observer, KindObserverPin)
	ps.ref("result", o.Result, KindTestResult)
	ps.ref("candidate snapshot", o.CandidateSnapshot, kindSnapshot)
	ps.ref("manifest", o.Manifest, KindProtectedTests)
	switch {
	case o.Phase == Analyst && o.Witness == nil:
		ps.add("the analyst phase has no Red witness")
	case o.Phase != Analyst && o.Witness != nil:
		ps.add("phase %s has a Red witness", o.Phase)
	case o.Witness != nil:
		o.Witness.check(&ps, open)
	}
	return ps.err()
}

func (w FailureWitness) check(ps *problems, open bool) {
	named := testPattern.MatchString(w.TestName)
	if open {
		_, named = openTest(w.TestName)
	}
	if !named || len(w.TestName) > MaxNameBytes {
		ps.add("witness test %q is not a package-qualified test name", w.TestName)
	}
	switch {
	case w.AssertionOutput == "":
		ps.add("the witness has no assertion output")
	case len(w.AssertionOutput) > MaxWitnessBytes:
		ps.add("the witness's output of %d bytes is over %d", len(w.AssertionOutput), MaxWitnessBytes)
	case digest([]byte(w.AssertionOutput)) != w.AssertionOutputDigest:
		ps.add("the witness's digest is not its output's")
	}
}

// Payload is the pin's ledger payload; an invalid pin is an error.
func (p ObserverPin) Payload() ([]byte, error) { return encode(KindObserverPin, p) }

// Payload is the input's ledger payload; an invalid input is an error.
func (in PhaseInput) Payload() ([]byte, error) { return encode(KindPhaseInput, in) }

// Payload is the manifest's ledger payload; an invalid manifest is an error.
func (m ProtectedTests) Payload() ([]byte, error) { return encode(KindProtectedTests, m) }

// Payload is the observation's ledger payload; an invalid observation is an error.
func (o PhaseObservation) Payload() ([]byte, error) { return encode(KindPhaseObservation, o) }

// DecodePin reads a tdd-observer-pin payload strictly.
func DecodePin(raw []byte) (ObserverPin, error) { return decode[ObserverPin](KindObserverPin, raw) }

// DecodePhaseInput reads a tdd-phase-input payload strictly.
func DecodePhaseInput(raw []byte) (PhaseInput, error) { return decode[PhaseInput](KindPhaseInput, raw) }

// DecodeManifest reads a tdd-protected-tests payload strictly.
func DecodeManifest(raw []byte) (ProtectedTests, error) {
	return decode[ProtectedTests](KindProtectedTests, raw)
}

// DecodeObservation reads a tdd-phase-observation payload strictly.
func DecodeObservation(raw []byte) (PhaseObservation, error) {
	return decode[PhaseObservation](KindPhaseObservation, raw)
}

type validated interface{ validate() error }

func encode(kind string, v validated) ([]byte, error) {
	if err := v.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", kind, err)
	}
	return json.Marshal(v)
}

// decode reads one JSON object with no repeated key at any depth, no unknown field and nothing
// after it, then validates it.
func decode[T validated](kind string, raw []byte) (T, error) {
	var v T
	if err := noRepeatedKeys(raw); err != nil {
		return v, fmt.Errorf("%s: %w", kind, err)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return v, fmt.Errorf("%s: %w", kind, err)
	}
	var trailing json.RawMessage
	if err := d.Decode(&trailing); err != io.EOF {
		return v, fmt.Errorf("%s: data after the payload", kind)
	}
	if err := v.validate(); err != nil {
		var zero T
		return zero, fmt.Errorf("%s: %w", kind, err)
	}
	return v, nil
}

// noRepeatedKeys walks the JSON tokens of raw and refuses an object that names a key twice, at any
// depth. A malformed value is left to the decoder's own error.
func noRepeatedKeys(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	type frame struct {
		object  bool
		keys    map[string]bool
		wantKey bool
	}
	var stack []*frame
	for {
		tok, err := d.Token()
		if err != nil {
			return nil // io.EOF, or malformed JSON the decoder reports
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if top != nil && top.object && top.wantKey {
			if key, ok := tok.(string); ok {
				if top.keys[key] {
					return fmt.Errorf("repeated key %q", key)
				}
				top.keys[key] = true
				top.wantKey = false
				continue
			}
		}
		switch tok {
		case json.Delim('{'):
			stack = append(stack, &frame{object: true, keys: map[string]bool{}, wantKey: true})
			continue
		case json.Delim('['):
			stack = append(stack, &frame{})
			continue
		case json.Delim('}'), json.Delim(']'):
			stack = stack[:len(stack)-1]
		}
		// a value ended: the enclosing object, if any, expects its next key
		if len(stack) > 0 && stack[len(stack)-1].object {
			stack[len(stack)-1].wantKey = true
		}
	}
}
