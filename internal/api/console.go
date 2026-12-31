package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// ErrUnknown is an unknown or malformed run or task id.
var ErrUnknown = errors.New("api: unknown")

// InvalidTask is a create the API refuses before anything is started. Reason is a fixed text that
// may be shown to the person; it never quotes the input.
type InvalidTask struct{ Reason string }

func (e *InvalidTask) Error() string { return e.Reason }

// Evidence is one ledger entry of a settled attempt, in sequence order.
type Evidence struct {
	Sequence, Revision    int
	Subject, Kind, Digest string
	Payload               json.RawMessage
	RecordedAt            time.Time
}

// RunView is the run view of data-flow contract row 14. While the attempt is open, Running is
// true and only AttemptID, TaskID, Phase and StartedAt are set (from the progress port). Once it
// is settled, everything but Phase is set, from storage.SettledReader only.
type RunView struct {
	AttemptID, TaskID                  string
	Running                            bool
	Phase                              string
	Slot                               int // a running attempt's execution slot
	Ordinal                            int
	Status, Reason, Model, FinalCommit string
	Usage                              json.RawMessage
	StartedAt, EndedAt, SettledAt      time.Time
	Ledger                             []Evidence
	// Judgment is the attempt's verdict (data-flow contract row 33), read through the settled read
	// port; nil while none is written. It never changes Status.
	Judgment *JudgmentView
}

// Verifying reports that the attempt is settled, has its candidate snapshot (the core's entry kind
// "candidate-snapshot") and no verdict yet: the verifier is judging it, or the engine's recovery
// will. It is derived from what the view already read, never stored. An attempt settled before step 3
// has no candidate snapshot and will never have a verdict (63c-4): it is never verifying.
func (v RunView) Verifying() bool {
	if v.Running || v.Judgment != nil {
		return false
	}
	for _, e := range v.Ledger {
		if e.Kind == "candidate-snapshot" {
			return true
		}
	}
	return false
}

// JudgmentView is a verdict as the run view shows it.
type JudgmentView struct {
	Outcome, Reason, Product, Step string
	Agree                          *bool           // nil when no re-run completed
	Gates                          json.RawMessage // one {gate, passed, reason} per gate, in order
	EvidenceDigest, SnapshotDigest string
	JudgedAt                       time.Time
}

// TaskView is a stored task.
type TaskView struct {
	ID, Project, BaseCommit, Instruction, CreatedBy string
	CreatedAt                                       time.Time

	// Console v2 S1b: the stored product input and landing target.
	ProductInput []byte
	Target       storage.Target
}

// Console is the port the console calls: the same validation, the same narrow create-and-start port
// and the same run view as the JSON routes.
type Console struct {
	h  *handler
	sw *switchHandler     // the switch (console_switch.go)
	as *assignmentHandler // the model assignment (console_assignment.go)
}

func newConsole(p ports, project Project, log *slog.Logger) (*Console, error) {
	h, err := newAPI(p, project, log)
	if err != nil {
		return nil, err
	}
	return &Console{h: h}, nil
}

// Create validates the instruction and creates a task on the project, as accountID, with the
// product input as sent ("" or null for none), and starts its attempt. The task's base commit is
// the project's configured base commit when baseCommit is "", and otherwise baseCommit, which must
// be a full lower-case commit id (the commitID pattern of create.go). The engine still refuses a
// base that is not the target ref's commit. It returns an *InvalidTask, an error wrapping
// storage.ErrAttemptOpen or ErrBadInput, or another failure whose text must not be shown to the
// person.
func (c *Console) Create(ctx context.Context, accountID, instruction, baseCommit, input string) (Created, error) {
	if problem := validInstruction(instruction); problem != "" {
		return Created{}, &InvalidTask{Reason: problem}
	}
	base := ""
	if baseCommit == "" {
		empty, err := c.emptyBase(ctx)
		if err != nil {
			return Created{}, err
		}
		base = empty
	}
	if baseCommit != "" {
		if !commitID.MatchString(baseCommit) {
			return Created{}, &InvalidTask{Reason: "base_commit must be a full lower-case commit id"}
		}
		base = baseCommit
	}
	return c.h.createAndStart(ctx, NewTask{Project: c.h.project.Name, BaseCommit: base, Instruction: instruction,
		CreatedBy: accountID, ProductInput: productInput([]byte(input))})
}

// emptyBase is the base of a console task created with no base commit: on a volume project the newest landed commit of
// its project, else (or when nothing has landed) the configured base.
func (c *Console) emptyBase(ctx context.Context) (string, error) {
	if !c.h.project.FromVolume {
		return c.h.project.BaseCommit, nil
	}
	newest, err := c.h.settled.NewestLandedCommit(ctx, c.h.project.Name)
	if err != nil || newest == "" {
		return c.h.project.BaseCommit, err
	}
	return newest, nil
}

// Run is the run view of the attempt id.
func (c *Console) Run(ctx context.Context, id string) (RunView, error) { return c.h.view(ctx, id) }

// Task reads the task id.
func (c *Console) Task(ctx context.Context, id string) (TaskView, error) {
	return c.h.taskView(ctx, id)
}

// Candidate is the review projection of the task id, the one GET /api/tasks/{id}/candidate serves.
// An unknown or malformed id is ErrUnknown.
func (c *Console) Candidate(ctx context.Context, id string) (CandidateView, error) {
	return c.h.candidateView(ctx, id)
}

// Decide records accountID's decision on the task id through the same checks and the one writer
// of POST /api/tasks/{id}/decisions, and returns the stored decision's id. Its errors are those of
// recordDecision. The console's forms are the owner console: a browser session (migration 018).
func (c *Console) Decide(ctx context.Context, accountID, id string, req DecisionRequest) (string, error) {
	d, err := c.h.recordDecision(ctx, auth.Principal{AccountID: accountID, Via: auth.ViaSession}, id, req)
	return d.ID, err
}

// LandingView is a settled landing result as the console shows it.
type LandingView struct {
	Outcome, FinalCommit, ExpectedOld, Observed, Reason string
	AlreadyThere                                        bool
	Again                                               bool // the result was stored before this request
}

// Land asks the engine to land the decision id as accountID, through the same port as POST
// /api/decisions/{id}/land, and returns the result read back through the settled port. A malformed
// id or an unknown decision is ErrUnknown; a result that cannot be read is ErrLandingUnresolved;
// other errors are those of the land port, or a failure whose text must not be shown.
func (c *Console) Land(ctx context.Context, accountID, decisionID string) (LandingView, error) {
	if !uuid.MatchString(decisionID) {
		return LandingView{}, ErrUnknown
	}
	again, err := c.h.landings.Land(ctx, decisionID, accountID)
	if err != nil {
		if errors.Is(err, storage.ErrNoDecision) {
			return LandingView{}, ErrUnknown
		}
		return LandingView{}, err
	}
	res, err := c.h.settled.LandingResult(ctx, decisionID)
	switch {
	case errors.Is(err, storage.ErrNoLandingResult):
		return LandingView{}, ErrLandingUnresolved
	case err != nil:
		return LandingView{}, err
	}
	return LandingView{Outcome: res.Outcome, FinalCommit: res.FinalCommit, ExpectedOld: res.ExpectedOld, Observed: res.Observed,
		Reason: res.Reason, AlreadyThere: res.AlreadyThere, Again: again}, nil
}
