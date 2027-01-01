package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/sandbox"
	"underswell/internal/sourcedriver"
	"underswell/internal/storage"
)

// The explicit land request (its crash windows, F1, "Import, ancestry and conditional update"). The
// approval is the intent; Land is the separate, explicit step. It runs under the engine's lock and
// Land's own exclusion (lanes B, dispatch.go): no other landing and no submission's target read
// runs at the same time; attempts may (they never write the target). It reads the settled decision
// and any terminal result first; with an approved decision and no result, the trusted target read
// decides:
//   - at the approved commit: landed, already there; nothing is written;
//   - at the recorded old commit: the project writer runs once;
//   - anywhere else, a missing, symbolic or malformed ref included: refused under F1; nothing is
//     written.
// An uncertain outcome settles nothing; the request fails and the writer never runs twice in it.
// Nothing here starts a sandbox, opens an attempt or calls a model.

var (
	// ErrNotApproved: the decision is a reject; nothing lands and nothing is settled.
	ErrNotApproved = errors.New("the decision is not an approval: nothing lands")
	// ErrLandingUnresolved: the outcome is unknown and nothing was settled; the next explicit request
	// reads the target again.
	ErrLandingUnresolved = errors.New("the landing is unresolved")
	// ErrLandingNotConfigured: this engine has no target reader, landing reads, project writer or
	// landing-result port.
	ErrLandingNotConfigured = errors.New("landing is not configured")
)

// LandingReads are the settled reads Land needs. *storage.SettledReader is the real one.
type LandingReads interface {
	// Decision reads a decision, or storage.ErrNoDecision.
	Decision(ctx context.Context, id string) (storage.StoredDecision, error)
	// LandingResult reads a decision's terminal result, or storage.ErrNoLandingResult.
	LandingResult(ctx context.Context, decisionID string) (storage.StoredLandingResult, error)
}

// LandingResults is the one landing-result write port, as uw_ledger. *storage.LandingResultWriter
// is the real one.
type LandingResults interface {
	Write(ctx context.Context, r storage.LandingResult) error
}

// Lander is the project writer: an engine-owned one-shot container that validates the candidate,
// imports its objects, checks the ancestry and updates the target from Old to New, once.
type Lander interface {
	// Land returns what it knows: an update, or a known refusal. An error means the outcome is
	// not known (for example the container was killed at its deadline).
	Land(ctx context.Context, req LandRequest) (LandWrite, error)
}

// The real ports.
var (
	_ LandingReads   = (*storage.SettledReader)(nil)
	_ LandingResults = (*storage.LandingResultWriter)(nil)
)

// LandRequest is one write's immutable binding, all from the settled decision.
type LandRequest struct {
	DecisionID    string
	Attempt       string // the final attempt: its retained candidate is uw-<attempt>-landing
	ProjectVolume string
	TargetRef     string
	Old, New      string
}

// LandWrite is the writer's known outcome: Updated, or Refused with its reason, before or at the
// expected-old update. Observed is the target's commit when the writer read it; empty means the
// commit the request read.
type LandWrite struct {
	Updated  bool
	Refused  string
	Observed string
}

// Land runs the explicit land request of one decision and returns its terminal result.
func (e *Engine) Land(ctx context.Context, decisionID, accountID string) (storage.LandingResult, error) {
	return e.land(ctx, decisionID, accountID, nil, nil)
}

// LandAsked is Land, and says as well whether the result was stored before this request, which then wrote nothing.
func (e *Engine) LandAsked(ctx context.Context, decisionID, accountID string) (storage.LandingResult, bool, error) {
	again := false
	r, err := e.land(ctx, decisionID, accountID, nil, &again)
	return r, again, err
}

// land is every form; bosun is nil for a person, and again, when given, is set on a result stored before.
func (e *Engine) land(ctx context.Context, decisionID, accountID string, bosun *BosunPorts, again *bool) (storage.LandingResult, error) {
	if e.cfg.Targets == nil || e.cfg.LandingReads == nil || e.cfg.Lander == nil || e.cfg.LandingResults == nil {
		return storage.LandingResult{}, fmt.Errorf("engine: %w", ErrLandingNotConfigured)
	}
	hold, err := e.beginLand(ctx)
	if err != nil {
		return storage.LandingResult{}, err
	}
	landed := false
	defer func() {
		hold.release()
		if landed {
			e.wake() // After the slot is free
		}
	}()
	d, stored, err := e.landingState(ctx, decisionID)
	if err != nil {
		return storage.LandingResult{}, err
	}
	if stored != nil {
		e.logRequester(*stored, accountID)
		e.destroyLandingIfThere(ctx, d.AttemptID, *stored)
		if again != nil {
			*again = true
		}
		return *stored, nil // a terminal result: no Git write
	}
	commit, err := e.cfg.Targets.ReadTarget(ctx, d.Repository, d.Ref, d.ExpectedOld)
	switch {
	case errors.Is(err, ErrTargetNotACommit):
		commit = "" // a ref that names no commit is "anywhere else"
	case e.logMetadata(err, "landing of "+decisionID):
		return storage.LandingResult{}, unresolved("read the target", ErrUnexpectedMetadata)
	case err != nil:
		return storage.LandingResult{}, unresolved("read the target", err)
	}
	if bosun != nil && commit != d.FinalCommit && commit != d.ExpectedOld {
		return storage.LandingResult{}, fmt.Errorf("engine: land %s: %w", decisionID, ErrMoved)
	}
	r, err := e.landAt(ctx, d, commit, bosun)
	if err != nil {
		return storage.LandingResult{}, err
	}
	// The writer can still find that the target is not what it was: for Bosun that is no refusal.
	if bosun != nil && targetChanged(r.Reason) {
		// Somebody may have brought the approved commit there: read once more, never write again.
		if commit, err = e.readAgain(ctx, d); err != nil || commit != d.FinalCommit {
			return storage.LandingResult{}, fmt.Errorf("engine: land %s: %w", decisionID, ErrMoved)
		}
		r, _ = e.landAt(ctx, d, commit, bosun) // at the approved commit nothing is written
	}
	r.RequestedBy = accountID // the result keeps who asked (migration 018)
	// Bosun's requests carry the first account's id: only the engine knows that it was him (design users v3, 4C).
	r.RequestedAs = storage.LandingByPerson
	if bosun != nil {
		r.RequestedAs = storage.LandingByBosun
		if r.AlreadyThere {
			r.RequestedAs = "" // found made: who made it is not recorded, so it is not told as his
		}
	}
	if err := e.cfg.LandingResults.Write(ctx, r); err != nil {
		return storage.LandingResult{}, unresolved("settle the result", err)
	}
	e.logRequester(r, accountID)
	landed = r.Outcome == "landed"
	e.destroyLanding(ctx, d.AttemptID, sandbox.LandingVolume(d.AttemptID), landingResultWhy(r))
	return r, nil
}

// destroyLanding is the destruction of a landing volume by a land request: through
// DestroyLanding only, by the engine as the actor, with the line of recover_landings.go in its
// form. A failed destruction is reported and never touches the stored result; a later Land of the
// decision, or the next start, retries it.
func (e *Engine) destroyLanding(ctx context.Context, id, volume, why string) {
	if err := e.cfg.Sandboxes.DestroyLanding(ctx, id); err != nil {
		e.logf("landing (actor: engine): volume %s of attempt %s could not be destroyed (%s): %v; it is retried at the next start", volume, id, why, err)
		return
	}
	e.logf("landing (actor: engine): volume %s of attempt %s is destroyed (%s)", volume, id, why)
}

// landingResultWhy is the reason a landing volume is destroyed once the decision has a terminal
// result.
func landingResultWhy(r storage.LandingResult) string {
	return "the landing result is " + r.Outcome
}

// destroyLandingIfThere is the optional path of option A: a Land that finds a stored terminal
// result destroys the volume of the attempt the decision names if it is still there, which closes
// the window between the result's write and the destruction. Any read failure keeps the volume
// and reports it; a volume that is gone is not touched. Only the volume of the attempt the
// decision names is ever destroyed.
func (e *Engine) destroyLandingIfThere(ctx context.Context, attempt string, r storage.LandingResult) {
	volumes, err := e.cfg.Sandboxes.LandingVolumes(ctx)
	var unresolved *sandbox.UnresolvedLandingsError
	switch {
	case errors.As(err, &unresolved):
		// As the listing at start does: ambiguous names are reported and never removed.
		for _, name := range unresolved.Names {
			e.logf("landing (actor: engine): volume %s resolves to no single attempt; it is left alone", name)
		}
	case err != nil:
		e.logf("landing (actor: engine): volume %s of attempt %s is kept: a read failed: %v", sandbox.LandingVolume(attempt), attempt, err)
		return
	}
	if volume, ok := volumes[attempt]; ok {
		e.destroyLanding(ctx, attempt, volume, landingResultWhy(r))
	}
}

// logRequester writes the one line that names who asked for a land request that settled or read a
// terminal result, with the result's own outcome word. The account id only.
func (e *Engine) logRequester(r storage.LandingResult, accountID string) {
	e.logf("land decision %s: %s (requested by account %s)", r.DecisionID, r.Outcome, accountID)
}

// landingState reads the approved decision and its terminal result, if it has one.
func (e *Engine) landingState(ctx context.Context, decisionID string) (storage.StoredDecision, *storage.LandingResult, error) {
	d, err := e.cfg.LandingReads.Decision(ctx, decisionID)
	if err != nil {
		return d, nil, fmt.Errorf("engine: land: %w", err)
	}
	if d.Action != "approve" {
		return d, nil, fmt.Errorf("engine: land %s: %w", decisionID, ErrNotApproved)
	}
	stored, err := e.cfg.LandingReads.LandingResult(ctx, d.ID)
	switch {
	case err == nil:
		return d, &stored.LandingResult, nil
	case errors.Is(err, storage.ErrNoLandingResult):
		return d, nil, nil
	}
	return d, nil, unresolved("read the terminal result", err)
}

// landAt is the result the target's commit decides: NEW settles with no write, OLD runs the
// writer once, anything else refuses under F1.
func (e *Engine) landAt(ctx context.Context, d storage.StoredDecision, commit string, bosun *BosunPorts) (storage.LandingResult, error) {
	r := storage.LandingResult{DecisionID: d.ID, FinalCommit: d.FinalCommit, ExpectedOld: d.ExpectedOld, Observed: commit}
	switch commit {
	case d.FinalCommit:
		r.Outcome, r.AlreadyThere = "landed", true
		return r, nil
	case d.ExpectedOld:
		if bosun != nil && (bosun.Look == nil || bosun.Begin == nil) {
			return r, fmt.Errorf("engine: %w", ErrLandingNotConfigured)
		}
		if e.cfg.Backups == nil {
			return r, fmt.Errorf("engine: land: %w: directory: --landing-backup-dir is not set", ErrLandingBackup)
		}
		if err := bosun.look(ctx, d); err != nil {
			return r, err // no backup for a landing that is held
		}
		dir, err := e.cfg.Backups.Backup(ctx, BackupRequest{DecisionID: d.ID, ProjectVolume: d.Repository, TargetRef: d.Ref, Commit: d.ExpectedOld})
		if err != nil {
			if bosun != nil {
				// The target may be why: it is read once more.
				switch commit, readErr := e.readAgain(ctx, d); {
				case readErr != nil || commit == d.ExpectedOld:
				case commit == d.FinalCommit:
					return e.landAt(ctx, d, commit, bosun)
				default:
					return r, fmt.Errorf("engine: land %s: %w", d.ID, ErrMoved)
				}
			}
			return r, fmt.Errorf("engine: land: %w", err)
		}
		e.logf("landing backup (actor: engine): decision %s: %s", d.ID, dir)
		// Between this and the writer stands nothing.
		if err := bosun.begin(ctx, d); err != nil {
			return r, err
		}
		w, err := e.cfg.Lander.Land(ctx, LandRequest{DecisionID: d.ID, Attempt: d.AttemptID, ProjectVolume: d.Repository,
			TargetRef: d.Ref, Old: d.ExpectedOld, New: d.FinalCommit})
		if err != nil {
			return r, unresolved("write the target", err)
		}
		return written(r, w)
	}
	r.Outcome, r.Reason = "refused", "the target ref is not at the reviewed base commit"
	return r, nil
}

// look asks Bosun's last look; a person's landing has none.
func (p *BosunPorts) look(ctx context.Context, d storage.StoredDecision) error {
	if p == nil {
		return nil
	}
	return held(p.Look(ctx, bindingOf(d)))
}

// begin is the last look again, after the backup, and then the mark that the write begins.
func (p *BosunPorts) begin(ctx context.Context, d storage.StoredDecision) error {
	if p == nil {
		return nil
	}
	if err := p.look(ctx, d); err != nil {
		return err
	}
	return held(p.Begin(ctx, bindingOf(d)))
}

// held: a port that fails is "no".
func held(err error) error {
	if err == nil {
		return nil
	}
	return &HeldError{err}
}

func bindingOf(d storage.StoredDecision) LandBinding {
	return LandBinding{DecisionID: d.ID, AttemptID: d.AttemptID, FinalCommit: d.FinalCommit,
		EvidenceDigest: d.EvidenceDigest, SnapshotDigest: d.SnapshotDigest, ReviewDigest: d.ReviewDigest,
		Repository: d.Repository, Ref: d.Ref, ExpectedOld: d.ExpectedOld}
}

// readAgain is the trusted target read once more, under the exclusion that is held. A ref that
// names no commit reads as "".
func (e *Engine) readAgain(ctx context.Context, d storage.StoredDecision) (string, error) {
	commit, err := e.cfg.Targets.ReadTarget(ctx, d.Repository, d.Ref, d.ExpectedOld)
	if errors.Is(err, ErrTargetNotACommit) {
		return "", nil
	}
	e.logMetadata(err, "landing of "+d.ID)
	return commit, err
}

// targetChanged: the writer's refusals that say the target is not what it was.
func targetChanged(reason string) bool {
	switch reason {
	case sourcedriver.LandCodeTargetMoved, sourcedriver.LandCodeUpdateRefused,
		sourcedriver.LandCodeTargetUnreadable, sourcedriver.LandCodeSymbolicTarget:
		return true
	}
	return false
}

// written is the result of the writer's known outcome.
func written(r storage.LandingResult, w LandWrite) (storage.LandingResult, error) {
	switch {
	case w.Updated:
		r.Outcome, r.Observed = "landed", r.FinalCommit
	case w.Refused != "":
		r.Outcome, r.Reason = "refused", w.Refused
		if w.Observed != "" {
			r.Observed = w.Observed
		}
	default:
		return r, unresolved("write the target", errors.New("the writer reported neither an update nor a refusal"))
	}
	return r, nil
}

func unresolved(step string, err error) error {
	return fmt.Errorf("engine: land: %s: %w: %v", step, ErrLandingUnresolved, err)
}
