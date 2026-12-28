package tdd

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// The subjects of the TDD evidence of one phase's attempt (one entry each, revision 1).
const (
	SubjectPin           = "tdd/observer-pin"
	SubjectPhaseInput    = "tdd/phase-input"
	SubjectStartManifest = "tdd/manifest/start"
	SubjectManifest      = "tdd/manifest/final"
	SubjectObservation   = "tdd/observation"

	// subjectSnapshot is the core's subject of the candidate-snapshot entry.
	subjectSnapshot = "snapshot/final"
)

// The gates of the TDD workflow.
const (
	GateObserverPinned  = "observer-pinned"
	GateAnalystRed      = "analyst-red"
	GateDeveloperGreen  = "developer-green"
	GateRefactorerGreen = "refactorer-green"
	GatePredecessor     = "predecessor-settled"
	GateLineage         = "candidate-lineage"
	GateProtected       = "protected-tests"
)

// Verdict is a settled phase's immutable verdict as the read adapter supplies it.
type Verdict struct {
	Outcome                        string
	Revision                       int64
	EvidenceDigest, SnapshotDigest string
}

// PhaseRecord is one settled phase, decoded: its attempt, its TDD evidence with each entry's
// reference, its observer result, its candidate snapshot and, for a predecessor, its verdict.
type PhaseRecord struct {
	AttemptID, TaskID string
	Ordinal           int
	Status            string
	FinalCommit       string

	Pin            ObserverPin
	PinRef         EvidenceRef
	Input          PhaseInput
	InputRef       EvidenceRef
	Result         Payload
	ResultRef      EvidenceRef
	SnapshotDigest string
	SnapshotRef    EvidenceRef
	StartManifest  *ProtectedTests // the Analyst's starting tree; nil for the other phases
	Manifest       ProtectedTests
	ManifestRef    EvidenceRef
	Observation    PhaseObservation
	ObservationRef EvidenceRef
	Verdict        *Verdict
}

// phase is the record's phase by its ordinal; "" for an ordinal that is no phase.
func (r PhaseRecord) phase() Phase {
	if r.Ordinal < 1 || r.Ordinal > len(phases) {
		return ""
	}
	return phases[r.Ordinal-1]
}

// Rerun is what the verifier's independent re-run gave: its result, the witness it collected
// for the named test (or why it could not), and the pin facts it ran under.
type Rerun struct {
	Result                          Payload
	Witness                         *FailureWitness
	WitnessProblem                  string
	ImageDigest, ProductBuildDigest string
}

// PhaseSet is the bounded, decoded, settled evidence set of one phase's judgment: the task's base
// commit, the judged phase (with no verdict yet), every earlier phase in order and the re-run (nil
// when none completed). Gates read only it; the trusted read adapter builds it.
type PhaseSet struct {
	TaskBaseCommit string
	Phase          PhaseRecord
	Predecessors   []PhaseRecord
	Rerun          *Rerun
}

// PhaseGate is a gate of the workflow, pure over a PhaseSet, applied to the phases it names.
type PhaseGate struct {
	Name   string
	Phases []Phase
	Judge  func(PhaseSet) product.Judgment
}

// Applies reports whether the gate judges phase ph.
func (g PhaseGate) Applies(ph Phase) bool {
	for _, p := range g.Phases {
		if p == ph {
			return true
		}
	}
	return false
}

// PhaseGates is every gate, in the order a verdict lists them.
func PhaseGates() []PhaseGate {
	return []PhaseGate{
		{Name: GateObserverPinned, Phases: phases, Judge: observerPinned},
		{Name: GateAnalystRed, Phases: []Phase{Analyst}, Judge: noSpacePhase(analystRed)},
		{Name: GateDeveloperGreen, Phases: []Phase{Developer}, Judge: noSpacePhase(crossTargetPhase(green))},
		{Name: GateRefactorerGreen, Phases: []Phase{Refactorer}, Judge: noSpacePhase(crossTargetPhase(green))},
		{Name: GatePredecessor, Phases: phases, Judge: predecessorSettled},
		{Name: GateLineage, Phases: phases, Judge: candidateLineage},
		{Name: GateProtected, Phases: phases, Judge: protectedTests},
	}
}

// judgment is a gate's answer from the problems it found: none passes.
func judgment(ps problems) product.Judgment {
	if err := ps.err(); err != nil {
		return product.Judgment{Reason: err.Error()}
	}
	return product.Judgment{Passed: true}
}

// observerPinned: every phase, its observation and its re-run use the exact initial pin, the
// Analyst's, by digest and revision, including image and product identity.
func observerPinned(s PhaseSet) product.Judgment {
	var ps problems
	initial, initialRef := s.Phase.Pin, s.Phase.PinRef
	if s.Phase.phase() != Analyst {
		if len(s.Predecessors) == 0 {
			ps.add("no analyst phase holds the initial pin")
			return judgment(ps)
		}
		initial, initialRef = s.Predecessors[0].Pin, s.Predecessors[0].PinRef
	}
	for _, r := range append(append([]PhaseRecord{}, s.Predecessors...), s.Phase) {
		if !samePin(r.Input.Observer, initialRef, r.AttemptID) {
			ps.add("the input of attempt %s names pin %s revision %d, not the initial pin %s revision %d", r.AttemptID, r.Input.Observer.Digest, r.Input.Observer.Revision, initialRef.Digest, initialRef.Revision)
		}
		if !samePin(r.Observation.Observer, initialRef, r.AttemptID) {
			ps.add("the observation of attempt %s names pin %s revision %d, not the initial pin %s revision %d", r.AttemptID, r.Observation.Observer.Digest, r.Observation.Observer.Revision, initialRef.Digest, initialRef.Revision)
		}
	}
	for _, d := range pinDiff(initial, s.Phase.Pin) {
		ps.add("the phase's observer differs from the initial pin: %s", d)
	}
	if r := s.Rerun; r != nil {
		if !initial.isRemote() && r.ImageDigest != initial.ImageDigest {
			ps.add("the re-run ran in image %s, the initial pin's is %s", r.ImageDigest, initial.ImageDigest)
		}
		if r.ProductBuildDigest != initial.ProductBuildDigest {
			ps.add("the re-run ran under product binary %s, the initial pin's is %s", r.ProductBuildDigest, initial.ProductBuildDigest)
		}
	}
	remoteMeasured(initial, s, &ps)
	return judgment(ps)
}

// samePin says ref, in the evidence of attempt own, names the initial pin: the same kind, subject,
// digest and revision, recorded by the initial pin's attempt (the Analyst's) or by own itself,
// since every phase records its own pin entry. No other attempt's entry is a phase's pin.
func samePin(ref, initial EvidenceRef, own string) bool {
	return (ref.AttemptID == initial.AttemptID || ref.AttemptID == own) &&
		ref.Kind == initial.Kind && ref.Subject == initial.Subject && ref.Digest == initial.Digest && ref.Revision == initial.Revision
}

// pinDiff names each field of b that differs from a, with both values.
func pinDiff(a, b ObserverPin) []string {
	var out []string
	if a.Command != b.Command {
		out = append(out, fmt.Sprintf("command %q, initially %q", b.Command, a.Command))
	}
	if !slices.Equal(a.Argv, b.Argv) {
		out = append(out, fmt.Sprintf("argv %q, initially %q", b.Argv, a.Argv))
	}
	if !slices.Equal(a.Env, b.Env) {
		out = append(out, fmt.Sprintf("env %q, initially %q", b.Env, a.Env))
	}
	if a.TimeoutMS != b.TimeoutMS {
		out = append(out, fmt.Sprintf("timeout %d ms, initially %d ms", b.TimeoutMS, a.TimeoutMS))
	}
	if a.StdoutCap != b.StdoutCap || a.StderrCap != b.StderrCap {
		out = append(out, fmt.Sprintf("output cap %d/%d, initially %d/%d", b.StdoutCap, b.StderrCap, a.StdoutCap, a.StderrCap))
	}
	if a.ImageDigest != b.ImageDigest {
		out = append(out, fmt.Sprintf("image %s, initially %s", b.ImageDigest, a.ImageDigest))
	}
	if a.ProductBuildDigest != b.ProductBuildDigest {
		out = append(out, fmt.Sprintf("product binary %s, initially %s (a workflow continues only under the binary it started with; start a new task)", b.ProductBuildDigest, a.ProductBuildDigest))
	}
	return append(out, remoteDiff(a, b)...)
}

// newSkips gives the judged run's skips that the settled Red, the first predecessor, did not have: each case that is
// no skipped case of the Red, and each group whose name the Red did not skip; with no predecessor every one is new.
func newSkips(s PhaseSet) (tests, groups []Skip) {
	var red Payload
	if len(s.Predecessors) > 0 {
		red = s.Predecessors[0].Result
	}
	left := map[Skip]int{}
	for _, k := range skipsOf(red).Records {
		left[k]++
	}
	for _, k := range skipsOf(s.Phase.Result).Records {
		switch {
		case left[k] > 0:
			left[k]--
		case !k.Group:
			tests = append(tests, k)
		case !slices.Contains(red.Skipped, k.name()):
			groups = append(groups, k)
		}
	}
	return tests, groups
}

// packageOf is the package part of a recorded test name ("<package>.Test<Name>").
func packageOf(test string) string {
	if i := strings.LastIndex(test, ".Test"); i > 0 {
		return test[:i]
	}
	return ""
}

// ownedBy reports whether name is test or one of its subtests.
func ownedBy(name, test string) bool { return name == test || strings.HasPrefix(name, test+"/") }

// analystRed: the named test fails by assertion; every baseline test passes; nothing else fails, no
// other package fails, no test of the Analyst's files is skipped (other skips are recorded and
// named), no timeout or truncation; the recorded witness is the named test's and the independent
// re-run's witness agrees with it, byte for byte or but for the object identities the runner prints
// (sameButIdentities).
func analystRed(s PhaseSet) product.Judgment {
	var ps problems
	r, in := s.Phase.Result, s.Phase.Input
	req := in.RequiredTest
	switch {
	case r.TimedOut:
		ps.add("the run timed out")
	case r.Truncated:
		ps.add("the run's output was truncated")
	case !slices.Contains(r.Failed, req):
		ps.add("the named test %s did not fail", req)
	}
	for _, b := range in.BaselineTests {
		if !slices.Contains(r.Passed, b) {
			ps.add("baseline test %s did not pass", b)
		}
	}
	var others []string
	for _, f := range r.Failed {
		// the named test's own parent or class failing with it is no other failing test
		if !ownedBy(f, req) && !ownedBy(req, f) && !slices.Contains(in.BaselineTests, f) {
			others = append(others, f)
		}
	}
	if len(others) > 0 {
		ps.add("other failing tests: %s", strings.Join(others, ", "))
	}
	for _, p := range r.FailedPackages {
		if p != packageOf(req) {
			ps.add("failed packages beyond the named test's: %s", p)
		}
	}
	outcomeProblems(s.Phase, &ps)
	if unrecorded(r) {
		ps.add("skipped tests: recorded names %s", skippedList(r.Skipped))
	}
	mine, unplaced := analystSkips(s.Phase)
	if len(mine) > 0 {
		ps.add("skipped tests that are or may be in the Analyst's test files %s", caseList(mine))
	}
	if len(unplaced) > 0 {
		ps.add("skipped tests that cannot be placed outside the Analyst's test files %s", caseList(unplaced))
	}
	if r.ExitCode == 0 {
		ps.add("exit code 0 is no Red run")
	}
	if r.ExitCode == observerFailedExit {
		ps.add("exit code %d: the observer itself failed", r.ExitCode)
	}
	w := s.Phase.Observation.Witness
	if w == nil || w.TestName != req {
		ps.add("the recorded witness is not of the named test %s", req)
	}
	but := ""
	switch rr := s.Rerun; {
	case rr == nil:
		ps.add("no re-run to compare the witness with")
	case rr.Witness == nil:
		ps.add("the re-run gave no witness: %s", rr.WitnessProblem)
	case w != nil && *rr.Witness != *w && sameButIdentities(s.Phase.Pin.Argv, *rr.Witness, *w):
		but = "; the re-run's output differs from it only in process-dependent object identities"
	case w != nil && *rr.Witness != *w:
		ps.add("the re-run's witness disagrees with the recorded one (re-run %s, recorded %s)", rr.Witness.AssertionOutputDigest, w.AssertionOutputDigest)
	}
	note := changingProblems(s, &ps)
	if len(ps) == 0 {
		reason := fmt.Sprintf("a valid Red of %s was witnessed (%s)%s", req, w.AssertionOutputDigest, but)
		if len(r.Skipped) > 0 {
			reason += "; the project skips tests " + caseList(skipsOf(r).Records)
		}
		return product.Judgment{Passed: true, Reason: reason + note}
	}
	return judgment(ps)
}

// green is developer-green and refactorer-green: the named test and every baseline test pass under
// the pin; no failure, failed package, timeout, truncation or nonzero exit, and no skipped test the
// Analyst's Red did not skip.
func green(s PhaseSet) product.Judgment {
	var ps problems
	r, in := s.Phase.Result, s.Phase.Input
	if r.TimedOut {
		ps.add("the run timed out")
	}
	if r.Truncated {
		ps.add("the run's output was truncated")
	}
	outcomeProblems(s.Phase, &ps)
	if unrecorded(r) {
		ps.add("skipped tests: recorded names %s", skippedList(r.Skipped))
	}
	if tests, groups := newSkips(s); len(tests) > 0 {
		ps.add("skipped tests that the Red did not skip %s", caseList(tests))
	} else if len(groups) > 0 {
		ps.add("skipped groups that the Red did not skip %s", caseList(groups))
	}
	if len(r.Failed) > 0 {
		ps.add("failing tests: %s", strings.Join(r.Failed, ", "))
	}
	if len(r.FailedPackages) > 0 {
		ps.add("failed packages: %s", strings.Join(r.FailedPackages, ", "))
	}
	for _, t := range append([]string{in.RequiredTest}, in.BaselineTests...) {
		if !slices.Contains(r.Passed, t) {
			ps.add("test %s did not pass", t)
		}
	}
	if r.ExitCode != 0 {
		ps.add("exit code %d", r.ExitCode)
	}
	note := changingProblems(s, &ps)
	if len(ps) > 0 {
		return judgment(ps)
	}
	if len(r.Skipped) > 0 {
		note = "; the project skips tests " + caseList(skipsOf(r).Records) + note
	}
	return product.Judgment{Passed: true, Reason: strings.TrimPrefix(note, "; ")}
}

// predecessorSettled: the phase references every earlier phase of its own task and workflow
// revision, in order, each settled succeeded with its passing immutable verdict, by attempt,
// revision and bound digests, and by its observation's exact reference.
func predecessorSettled(s PhaseSet) product.Judgment {
	var ps problems
	refs, want := s.Phase.Input.Predecessors, s.Phase.Ordinal-1
	if len(refs) != want {
		ps.add("phase %s references %d predecessors; it needs %d", s.Phase.phase(), len(refs), want)
		return judgment(ps)
	}
	if len(s.Predecessors) != len(refs) {
		ps.add("%d predecessors were supplied for %d references", len(s.Predecessors), len(refs))
		return judgment(ps)
	}
	for i, ref := range refs {
		p := s.Predecessors[i]
		if p.TaskID != s.Phase.TaskID {
			ps.add("predecessor %s belongs to task %s, not to task %s", p.AttemptID, p.TaskID, s.Phase.TaskID)
		}
		if p.Ordinal != i+1 {
			ps.add("predecessor %s has ordinal %d, not %d", p.AttemptID, p.Ordinal, i+1)
		}
		if p.Input.Workflow != s.Phase.Input.Workflow || p.Input.WorkflowRevision != s.Phase.Input.WorkflowRevision {
			ps.add("predecessor %s ran workflow %s revision %d, not %s revision %d", p.AttemptID, p.Input.Workflow, p.Input.WorkflowRevision, s.Phase.Input.Workflow, s.Phase.Input.WorkflowRevision)
		}
		if p.Status != "succeeded" {
			ps.add("predecessor %s settled with status %s", p.AttemptID, p.Status)
		}
		switch v := p.Verdict; {
		case v == nil:
			ps.add("predecessor %s has no verdict", p.AttemptID)
		case v.Outcome != "pass" || v.Revision != 1:
			ps.add("predecessor %s has verdict %s (revision %d), not a passing one", p.AttemptID, v.Outcome, v.Revision)
		default:
			if ref.VerdictEvidenceDigest != v.EvidenceDigest {
				ps.add("the reference names verdict evidence digest %s; predecessor %s's verdict has %s", ref.VerdictEvidenceDigest, p.AttemptID, v.EvidenceDigest)
			}
			if ref.VerdictSnapshotDigest != v.SnapshotDigest {
				ps.add("the reference names verdict snapshot digest %s; predecessor %s's verdict has %s", ref.VerdictSnapshotDigest, p.AttemptID, v.SnapshotDigest)
			}
		}
		if ref.VerdictAttemptID != p.AttemptID {
			ps.add("the reference names the verdict of attempt %s, not of predecessor %s", ref.VerdictAttemptID, p.AttemptID)
		}
		if ref.Observation != p.ObservationRef {
			ps.add("the reference names observation %s revision %d, not predecessor %s's %s revision %d", ref.Observation.Digest, ref.Observation.Revision, p.AttemptID, p.ObservationRef.Digest, p.ObservationRef.Revision)
		}
	}
	return judgment(ps)
}

// candidateLineage: the phase started from the exact accepted commit before it (the task's base
// for the Analyst), and its result, manifest and observation resolve to its own settled final
// candidate; each predecessor's verdict is bound to its own candidate snapshot.
func candidateLineage(s PhaseSet) product.Judgment {
	var ps problems
	p := s.Phase
	start := s.TaskBaseCommit
	if p.phase() != Analyst {
		if len(s.Predecessors) == 0 {
			ps.add("no predecessor to start from")
			return judgment(ps)
		}
		start = s.Predecessors[len(s.Predecessors)-1].FinalCommit
	}
	kept := ""
	if p.FinalCommit == start {
		kept = keptHead(s, &ps)
	}
	if p.Input.BaseCommit != start {
		ps.add("the phase started from %s, not from the accepted commit %s", p.Input.BaseCommit, start)
	}
	if p.Result.Commit != p.FinalCommit {
		ps.add("the result ran on %s, not on the final commit %s", p.Result.Commit, p.FinalCommit)
	}
	if p.Manifest.Commit != p.FinalCommit || p.Manifest.SnapshotDigest != p.SnapshotDigest {
		ps.add("the manifest is of commit %s and snapshot %s, not of the candidate %s, %s", p.Manifest.Commit, p.Manifest.SnapshotDigest, p.FinalCommit, p.SnapshotDigest)
	}
	o := p.Observation
	if o.Phase != p.phase() {
		ps.add("the observation is of phase %s, not %s", o.Phase, p.phase())
	}
	for _, c := range []struct {
		what      string
		got, want EvidenceRef
	}{
		{"input", o.PhaseInput, p.InputRef}, {"result", o.Result, p.ResultRef},
		{"candidate snapshot", o.CandidateSnapshot, p.SnapshotRef}, {"manifest", o.Manifest, p.ManifestRef},
	} {
		if c.got != c.want {
			ps.add("the observation names another %s (%s revision %d of attempt %s)", c.what, c.got.Digest, c.got.Revision, c.got.AttemptID)
		}
	}
	for _, q := range s.Predecessors {
		if q.Verdict != nil && q.Verdict.SnapshotDigest != q.SnapshotDigest {
			ps.add("predecessor %s's verdict names snapshot %s; its candidate snapshot is %s", q.AttemptID, q.Verdict.SnapshotDigest, q.SnapshotDigest)
		}
	}
	if j := judgment(ps); !j.Passed || kept == "" {
		return j
	}
	return product.Judgment{Passed: true, Reason: kept}
}

// keptHead judges a phase whose final commit is its starting commit: only the Refactorer may keep the
// Developer head, bound to the snapshot the Developer's passing verdict judged. It returns the
// refactor-unchanged record, or "" after adding the problem.
func keptHead(s PhaseSet, ps *problems) string {
	p := s.Phase
	if p.phase() != Refactorer {
		ps.add("phase %s made no commit on top of %s", p.phase(), p.FinalCommit)
		return ""
	}
	dev := s.Predecessors[len(s.Predecessors)-1]
	if dev.SnapshotDigest != p.SnapshotDigest || dev.Verdict == nil || dev.Verdict.SnapshotDigest != p.SnapshotDigest {
		ps.add("the Developer head %s is kept with snapshot %s, not the Developer's judged snapshot %s", p.FinalCommit, p.SnapshotDigest, dev.SnapshotDigest)
		return ""
	}
	return fmt.Sprintf("refactor-unchanged: the Developer head %s, snapshot %s, verdict %s", p.FinalCommit, p.SnapshotDigest, dev.Verdict.EvidenceDigest)
}

// protectedTests: every protected path matches its reference by presence, mode, content digest and
// symlink target. For the Analyst the reference is its starting tree and it may only add new paths
// under its test paths: an existing file stays protected there too; from the Developer on it is the
// Analyst's candidate manifest, which the input must name, and only the implementation allowlist
// may change.
func protectedTests(s PhaseSet) product.Judgment {
	var ps problems
	p, in := s.Phase, s.Phase.Input
	var ref ProtectedTests
	var free []string
	if p.phase() == Analyst {
		if p.StartManifest == nil {
			ps.add("the analyst phase has no start manifest")
			return judgment(ps)
		}
		if p.StartManifest.Commit != in.BaseCommit {
			ps.add("the start manifest is of commit %s, not the base %s", p.StartManifest.Commit, in.BaseCommit)
		}
		ref, free = *p.StartManifest, in.TestPaths
	} else {
		if len(s.Predecessors) == 0 {
			ps.add("no analyst manifest to protect")
			return judgment(ps)
		}
		an := s.Predecessors[0]
		if in.ProtectedManifest == nil || *in.ProtectedManifest != an.ManifestRef {
			ps.add("the input does not name the analyst's manifest %s revision %d", an.ManifestRef.Digest, an.ManifestRef.Revision)
		}
		ref, free = an.Manifest, in.Implementation
	}
	if changed := changedPaths(ref.Entries, p.Manifest.Entries, free, p.phase() == Analyst); len(changed) > 0 {
		ps.add("protected paths changed: %s", strings.Join(changed, ", "))
	}
	return judgment(ps)
}

// maxNamed bounds how many changed paths a reason names.
const maxNamed = 20

// changedPaths names, sorted, every path outside free whose entry differs between a and b, or that
// is in one only. With newOnly, free covers only paths absent from a: an existing entry stays
// protected inside free (the Analyst may add designated tests, never change an existing file). A
// submodule is never free, and nor is what a protected link of a leads to.
func changedPaths(a, b []ManifestEntry, free []string, newOnly bool) []string {
	ma, mb := byEntryPath(a), byEntryPath(b)
	guard := guarded(ma, func(p string) bool {
		existing := false
		if newOnly {
			_, to, ok := followLinks(ma, p)
			_, direct := ma[p]
			_, linked := ma[to]
			existing = direct || ok && linked
		}
		return !writepaths.Allows(free, p) || existing
	})
	var out []string
	for path := range union(ma, mb) {
		ea, inA := ma[path]
		eb, inB := mb[path]
		// Only a changed entry is asked: the guard follows links.
		if (inA != inB || ea != eb) && (len(free) == 0 || ea.Mode == ModeGitlink || eb.Mode == ModeGitlink || guard(path)) {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	if len(out) > maxNamed {
		out = append(out[:maxNamed], fmt.Sprintf("and %d more", len(out)-maxNamed))
	}
	return out
}

func union(a, b map[string]ManifestEntry) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// payload is the result's JSON as the observer records it.
func (p Payload) payload() ([]byte, error) { return json.Marshal(p) }

// exitZeroOf is step 1's gate on a recorded payload.
func exitZeroOf(raw []byte) product.Judgment {
	return exitZero(product.Evidence{Kind: KindTestResult, Payload: raw})
}
