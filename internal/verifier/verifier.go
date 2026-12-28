// Package verifier is the independent verifier of step 3. It judges one settled attempt: it reads the attempt
// and its evidence only through the settled read port, decodes every entry with the registered kinds, applies
// the product's gates as pure functions, checks the candidate snapshot's content digest (63a), re-runs each
// product tool on the snapshot in the verifier container through the bounded exec path, requires that the two
// runs agree, and writes one verdict through the one write port. A rebuild in which no model ran is judged on
// its recorded run with no re-run (OneRun). It never changes an attempt: it holds no engine handle and no
// database handle (a guard checks it).
package verifier

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"underswell/internal/models"
	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// KindCandidateSnapshot is the core's kind of the candidate snapshot entry (data-flow contract row
// 31); the engine records it.
const KindCandidateSnapshot = "candidate-snapshot"

// Outcomes of a verdict.
const (
	Pass  = "pass"
	Fail  = "fail"
	Error = "error"
)

// Settled is the one typed read port for settled attempts. storage.SettledReader is the real one.
type Settled interface {
	Attempt(ctx context.Context, attemptID string) (storage.SettledAttempt, error)
	Ledger(ctx context.Context, attemptID string) ([]storage.LedgerRecord, error)
	// Phases and Verdict are the task's settled phases and their verdicts, for set gates.
	Phases(ctx context.Context, taskID string) ([]position.Phase, error)
	Verdict(ctx context.Context, attemptID string) (storage.StoredVerdict, error)
	// TaskInput is a stored task's product input, nil when it has none.
	TaskInput(ctx context.Context, taskID string) ([]byte, error)
	// BoundAssignment is the revision a task binds: its id (0 for none), its digest and its entries
	// (the model check).
	BoundAssignment(ctx context.Context, taskID string) (int64, string, []models.Entry, error)
}

// Verdicts is the one write port for verdicts. storage.VerdictWriter is the real one.
type Verdicts interface {
	Write(ctx context.Context, v storage.Verdict) error
}

// Containers is the verifier container and nothing else of the sandbox engine. *sandbox.Engine is
// the real one. None of its methods removes or changes an attempt's objects: the engine destroys
// the snapshot, the verifier container with it, after the verdict.
type Containers interface {
	// StartVerifier starts the verifier container of the attempt from the image digest the attempt
	// recorded; a snapshot volume that does not exist is sandbox.ErrSnapshotMissing.
	StartVerifier(ctx context.Context, attemptID, image string) (*sandbox.Sandbox, error)
	// SnapshotDigest recomputes the content digest of the mounted snapshot (check 63a).
	SnapshotDigest(ctx context.Context, sb *sandbox.Sandbox) (string, error)
	// ExecBounded is the bounded exec path, unchanged.
	ExecBounded(ctx context.Context, sb *sandbox.Sandbox, spec sandbox.ExecSpec) (sandbox.ExecResult, error)
}

// Config holds every port and setting of a Verifier; New refuses a missing one.
type Config struct {
	Settled    Settled
	Verdicts   Verdicts
	Containers Containers
	Product    product.Product
	// Products is the set a task's product is selected from by its stored input; nil is {Product}.
	Products product.Set
	// Stored are the products a stored task may also be of (product.Set.SelectStored).
	Stored product.Set
	// CoreKinds are the kinds the core records (the engine's); with the product's kinds they are
	// the registered kinds. An entry of any other kind fails the verdict.
	CoreKinds []string
	Log       io.Writer
	// BinaryDigest is the engine binary's digest, read once at the engine's start: a set gate compares
	// the re-run's with the pin's. Required when the product has set gates; "" when the engine has not
	// read it, which errors a set-gated verdict.
	BinaryDigest func() string
	// Deps checks and mounts the dependency preparation an attempt recorded (the dynamic sandbox); nil when there is none.
	Deps DepsChecker
	// Projects gives the project of an attempt's task, the owner of the preparation it may use; nil refuses a recorded preparation.
	Projects ProjectReader
	// StartOpen starts the verifier of an open product's attempt; nil on a server without an open project.
	StartOpen func(ctx context.Context, attemptID, image string) (*sandbox.Sandbox, error)
}

// Verifier judges settled attempts.
type Verifier struct {
	cfg Config
	// start is the product's start step resolved against the owner's list, or nil when the product has
	// none.
	start *product.StartSpec
}

// New returns a verifier over the given ports. Every port is required. The product must have
// exactly one tool, whose re-run is the verdict's rerun. Each phase of its workflow is judged as
// its own step: the attempt's ordinal is its step, whose role names the verdict's step and whose
// gates judge its evidence.
func New(c Config) (*Verifier, error) {
	for _, p := range []struct {
		name string
		nil  bool
	}{
		{"Settled", c.Settled == nil}, {"the verdict write port", c.Verdicts == nil}, {"Containers", c.Containers == nil},
		{"Log", c.Log == nil}, {"CoreKinds", len(c.CoreKinds) == 0},
	} {
		if p.nil {
			return nil, fmt.Errorf("verifier: %s is not set", p.name)
		}
	}
	if err := product.Check(c.Product, c.CoreKinds); err != nil {
		return nil, fmt.Errorf("verifier: Product: %w", err)
	}
	if len(c.Product.Tools) != 1 {
		return nil, fmt.Errorf("verifier: product %q has %d tools; step 3 re-runs exactly one", c.Product.Name, len(c.Product.Tools))
	}
	if c.Product.HasSetGates() && c.BinaryDigest == nil {
		return nil, fmt.Errorf("verifier: product %q has set gates and BinaryDigest is not set", c.Product.Name)
	}
	if !slices.Contains(c.CoreKinds, KindCandidateSnapshot) {
		return nil, fmt.Errorf("verifier: CoreKinds does not register %s", KindCandidateSnapshot)
	}
	start, ok, err := c.Product.StartSpec()
	if err != nil {
		return nil, fmt.Errorf("verifier: Product: %w", err)
	}
	v := &Verifier{cfg: c}
	if ok {
		v.start = &start
	}
	// Each product of the set is checked as Product is.
	for i, p := range c.Products {
		m := c
		m.Product, m.Products = p, nil
		if _, err := New(m); err != nil {
			return nil, fmt.Errorf("verifier: product %d of the set: %w", i+1, err)
		}
	}
	return v, nil
}

// GateResult is one gate's judgment in a verdict, in the product's order.
type GateResult struct {
	Gate   string `json:"gate"`
	Passed bool   `json:"passed"`
	Reason string `json:"reason"`
}

// snapshotEntry is the payload of the candidate-snapshot entry.
type snapshotEntry struct {
	Commit        string `json:"commit"`
	ContentDigest string `json:"content_digest"`
	Volume        string `json:"volume"`
	SandboxImage  string `json:"sandbox_image"`
}

// judgment is what one verification found, before it is written.
type judgment struct {
	task     string             // the attempt's task
	record   error              // why its toolchain record cannot be used (deps_provenance.go), or nil
	p        product.Product    // the attempt's product
	start    *product.StartSpec // its start step, or nil
	v        storage.Verdict
	gates    []GateResult
	fails    []string
	problems []string // infrastructure failures: the verdict is "error"
	cut      error    // a re-run whose stream was cut (product.ErrIncompleteRun): no verdict
	rebuild  bool     // a rebuild in which no model ran: judged on one run
	single   bool     // the rebuild's recorded result was judged alone, after check 63a
}

func (j *judgment) fail(format string, args ...any) {
	j.fails = append(j.fails, fmt.Sprintf(format, args...))
}
func (j *judgment) problem(format string, args ...any) {
	j.problems = append(j.problems, fmt.Sprintf(format, args...))
}

// Verify judges the settled attempt and writes its verdict, which it returns. An attempt that
// cannot be read as settled, or whose ordinal is no step of the workflow, is an error and no
// verdict is written; so is a re-run whose stream was cut, except in the start's recovery (there it
// is an "error" verdict). Every other failure is a verdict: "error" for an infrastructure failure,
// final (63d); "fail" for evidence that does not pass, an unregistered kind, no candidate or a
// disagreement; "pass" only after a completed re-run that agrees, or for a rebuild in which no
// model ran its recorded run (OneRun), with every gate passed. A verdict the write port refuses is
// an error.
func (vf *Verifier) Verify(ctx context.Context, attemptID string) (storage.Verdict, error) {
	a, err := vf.cfg.Settled.Attempt(ctx, attemptID)
	if err != nil {
		return storage.Verdict{}, fmt.Errorf("verifier: read attempt %s: %w", attemptID, err)
	}
	recs, err := vf.cfg.Settled.Ledger(ctx, attemptID)
	if err != nil {
		return storage.Verdict{}, fmt.Errorf("verifier: read the evidence of attempt %s: %w", attemptID, err)
	}
	p, start, err := vf.product(ctx, a)
	if err != nil {
		return storage.Verdict{}, fmt.Errorf("verifier: attempt %s: %w", attemptID, err)
	}
	rec, prepared, recErr := recordOf(recs)
	if recErr == nil {
		recErr = vf.recordProvenance(ctx, a, p, rec, prepared)
	}
	if prepared {
		p = p.ForDynamic().ForBuildTool(rec.dep.BuildTool) // the attempt ran on prepared dependencies: its observer is the product's dynamic form for the build tool it recorded
	}
	steps := p.Workflow
	if a.Ordinal < 1 || a.Ordinal > len(steps) {
		return storage.Verdict{}, fmt.Errorf("verifier: attempt %s: its ordinal %d is no step of the workflow of %d steps", attemptID, a.Ordinal, len(steps))
	}
	step := steps[a.Ordinal-1]
	j := &judgment{task: a.TaskID, record: recErr, p: p, start: start, v: storage.Verdict{
		AttemptID: attemptID, EvidenceDigest: storage.EvidenceDigest(recs), Product: p.Name, Step: step.Role,
	}}
	registered := vf.checkKinds(j, recs)
	id, digest, entries, err := vf.cfg.Settled.BoundAssignment(ctx, a.TaskID)
	if err != nil {
		return storage.Verdict{}, fmt.Errorf("verifier: attempt %s: read the revision its task binds: %w", attemptID, err)
	}
	vf.judgeModelOf(ctx, j, recs, a, step.Role, boundRevision{id: id, digest: digest, entries: entries}) // lanes B: or a rebuild's
	vf.applyGates(j, recs, step.Gates)
	snap, ok := vf.snapshot(j, recs)
	var rerun *product.RerunFacts
	switch {
	case !ok:
	case !registered:
		// The evidence already fails the verdict; the candidate is not re-run on it.
	case snap.Commit != a.FinalCommit:
		j.fail("the candidate-snapshot entry names commit %s, not the attempt's final commit %q", snap.Commit, a.FinalCommit)
	default:
		rerun = vf.rerun(ctx, j, snap, recs)
	}
	if j.cut != nil {
		// A cut re-run is no result. No verdict is written: the snapshot stays, and the recovery at the
		// next start judges the attempt again. In the recovery (product.FinalRerun) a cut re-run is a
		// problem instead: a final "error".
		return storage.Verdict{}, fmt.Errorf("verifier: attempt %s has no verdict: %w", attemptID, j.cut)
	}
	vf.applySetGates(ctx, j, a, recs, step.SetGates, rerun)
	j.v.Outcome, j.v.Reason = outcome(j)
	gates, err := json.Marshal(j.gates)
	if err != nil {
		return storage.Verdict{}, fmt.Errorf("verifier: gates: %w", err)
	}
	j.v.Gates = gates
	if err := vf.cfg.Verdicts.Write(ctx, j.v); err != nil {
		return storage.Verdict{}, fmt.Errorf("verifier: write the verdict of attempt %s: %w", attemptID, err)
	}
	fmt.Fprintf(vf.cfg.Log, "verifier (actor: verifier, attempt %s): verdict %s %s\n", attemptID, j.v.Outcome, j.v.Reason)
	return j.v, nil
}

// product is the attempt's product and start step: with a set, the one its task's input selects.
func (vf *Verifier) product(ctx context.Context, a storage.SettledAttempt) (product.Product, *product.StartSpec, error) {
	if len(vf.cfg.Products) == 0 {
		return vf.cfg.Product, vf.start, nil
	}
	input, err := vf.cfg.Settled.TaskInput(ctx, a.TaskID)
	if err != nil {
		return product.Product{}, nil, err
	}
	p, err := vf.cfg.Products.SelectStored(vf.cfg.Stored, input)
	if err != nil {
		return product.Product{}, nil, err
	}
	start, ok, err := p.StartSpec()
	if !ok {
		return p, nil, err
	}
	return p, &start, nil
}

// checkKinds decodes every entry with its registered kind: a core kind is the core's own record;
// a product kind is decoded strictly with the product's decoder. An entry of a kind nobody
// registered, or that does not decode, fails the verdict. It reports whether every entry passed.
func (vf *Verifier) checkKinds(j *judgment, recs []storage.LedgerRecord) bool {
	ok := true
	for _, r := range recs {
		if slices.Contains(vf.cfg.CoreKinds, r.Kind) {
			continue
		}
		k, found := j.kind(r.Kind)
		switch {
		case !found:
			j.fail("unregistered evidence kind %q (%s, sequence %d)", r.Kind, r.Subject, r.Sequence)
			ok = false
		default:
			if err := k.Decode(r.Payload); err != nil {
				j.fail("evidence %s (%s, sequence %d) does not decode: %v", r.Kind, r.Subject, r.Sequence, err)
				ok = false
			}
		}
	}
	return ok
}

func (j *judgment) kind(name string) (product.Kind, bool) {
	for _, k := range j.p.Kinds {
		if k.Name == name {
			return k, true
		}
	}
	return product.Kind{}, false
}

// applyGates applies each of the product's gates that the step names, in the product's order, as
// a pure function to every settled entry of its kind. A gate with no entry of its kind does not
// pass.
func (vf *Verifier) applyGates(j *judgment, recs []storage.LedgerRecord, step []string) {
	for _, g := range j.p.Gates {
		if !slices.Contains(step, g.Name) {
			continue
		}
		res := GateResult{Gate: g.Name, Passed: true}
		seen := 0
		for _, r := range recs {
			if r.Kind != g.Kind {
				continue
			}
			seen++
			if jg := g.Judge(product.Evidence{Kind: r.Kind, Payload: r.Payload}); !jg.Passed && res.Passed {
				res.Passed, res.Reason = false, jg.Reason
			}
		}
		if seen == 0 {
			res.Passed, res.Reason = false, fmt.Sprintf("no evidence of kind %s", g.Kind)
		}
		if !res.Passed {
			j.fail("gate %s: %s", g.Name, res.Reason)
		}
		j.gates = append(j.gates, res)
	}
}

// snapshot reads the attempt's candidate-snapshot entry. An attempt with none has no candidate,
// which fails the verdict; more than one, or one that does not decode, is an infrastructure fault
// of the engine's record. The verdict names the entry's content digest whenever there is one, as
// the write port's trigger requires (63f).
func (vf *Verifier) snapshot(j *judgment, recs []storage.LedgerRecord) (snapshotEntry, bool) {
	var found []storage.LedgerRecord
	for _, r := range recs {
		if r.Kind == KindCandidateSnapshot {
			found = append(found, r)
		}
	}
	if len(found) == 0 {
		j.fail("no candidate: the attempt has no candidate snapshot")
		return snapshotEntry{}, false
	}
	var s snapshotEntry
	err := json.Unmarshal(found[0].Payload, &s)
	j.v.SnapshotDigest = s.ContentDigest
	switch {
	case len(found) > 1:
		j.problem("the attempt has %d candidate-snapshot entries, not one", len(found))
	case err != nil:
		j.problem("the candidate-snapshot entry does not decode: %v", err)
	default:
		return s, true
	}
	return snapshotEntry{}, false
}

// rerun is check 63a and the observer re-run: the verifier container starts from the image the
// attempt recorded, the snapshot's content digest is recomputed and compared with the entry, and
// only then each product tool is re-run on it and compared with the recorded payload by its kind's
// agreement.
func (vf *Verifier) rerun(ctx context.Context, j *judgment, snap snapshotEntry, recs []storage.LedgerRecord) *product.RerunFacts {
	sb, err := vf.startVerifier(ctx, j, recs, snap.SandboxImage)
	if err != nil {
		j.problem("snapshot check: %v", err)
		return nil
	}
	digest, err := vf.cfg.Containers.SnapshotDigest(ctx, sb)
	switch {
	case err != nil:
		j.problem("snapshot check: %v", err)
		return nil
	case digest != snap.ContentDigest:
		j.problem("snapshot check: the snapshot's content digest is %s, its candidate-snapshot entry says %s; the observer was not re-run", digest, snap.ContentDigest)
		return nil
	}
	tool := j.p.Tools[0]
	recorded, ok := recordedPayload(recs, tool)
	if !ok {
		j.fail("no recorded %s result of tool %s to compare the re-run with", tool.Kind, tool.Name)
		return nil
	}
	if j.rebuild {
		j.oneRun(snap.Commit, recorded) // No start step, no second observer run
		return nil
	}
	// The product's start step runs in the verifier container after the snapshot's digest matched and
	// before the observer, through the same bounded exec. A start that could not run, timed out,
	// exited non-zero or was truncated is a problem of the verification (an error verdict, final),
	// never an observer result or a gate result; the reason is one fixed line.
	if j.start != nil {
		sres, serr := vf.cfg.Containers.ExecBounded(ctx, sb, j.start.Exec)
		if err := j.start.Failed(sres, serr); err != nil {
			j.problem("%v", err)
			return nil
		}
	}
	res, err := vf.cfg.Containers.ExecBounded(ctx, sb, tool.SpecFor(nil, recorded))
	if err != nil {
		j.problem("re-run of %s: %v", tool.Name, err)
		return nil
	}
	out, err := tool.Result(snap.Commit, res)
	if errors.Is(err, product.ErrIncompleteRun) && !product.IsFinalRerun(ctx) {
		j.cut = fmt.Errorf("re-run of %s: %w", tool.Name, err)
		return nil
	}
	if err != nil {
		j.problem("re-run of %s: %v", tool.Name, err)
		return nil
	}
	j.v.Rerun = out.Payload
	k, _ := j.kind(tool.Kind)
	a := k.Agree(snap.Commit, recorded, out.Payload)
	j.v.Agree = &a.Agree
	if !a.Agree {
		j.fail("%s", a.Reason)
	}
	return &product.RerunFacts{Payload: out.Payload, Stdout: res.Stdout, ImageDigest: snap.SandboxImage}
}

func recordedPayload(recs []storage.LedgerRecord, tool product.Tool) (json.RawMessage, bool) {
	for _, r := range recs {
		if r.Kind == tool.Kind && r.Subject == tool.Subject {
			return r.Payload, true
		}
	}
	return nil, false
}

// outcome is fail closed (63d): any infrastructure failure is "error"; any failure is "fail";
// "pass" needs a completed re-run that agrees and every gate passed, or, for a rebuild in which no
// model ran, its recorded run judged alone after check 63a (reason OneRun).
func outcome(j *judgment) (string, string) {
	switch {
	case len(j.problems) > 0:
		return Error, strings.Join(append(slices.Clone(j.problems), j.fails...), "; ")
	case len(j.fails) > 0:
		return Fail, strings.Join(j.fails, "; ")
	case j.single:
		return Pass, OneRun
	case j.v.Agree == nil || !*j.v.Agree:
		return Error, "no re-run completed, so the verdict cannot pass"
	}
	return Pass, ""
}
