package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"underswell/internal/evidence"
	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/proxy"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
	"underswell/internal/streamwatch"
	"underswell/internal/toolserver"
)

// Streamer follows the standard output of a container. DockerLogs is the real one.
type Streamer interface {
	Follow(ctx context.Context, container string) (io.ReadCloser, error)
}

// Store is what the engine does with its database role: open an attempt and settle it.
// storage.EngineStore is the real one. Nothing else writes those rows.
type Store interface {
	AttemptStarts // a later attempt's open and an attempt's selection (selection.go)
	// CreateTaskAndOpenAttempt stores a task and opens its attempt in one statement;
	// storage.ErrAttemptOpen leaves neither row written.
	CreateTaskAndOpenAttempt(ctx context.Context, t storage.NewTask, engineInstance string) (taskID, attemptID string, err error)
	Settle(ctx context.Context, s storage.Settlement) error
}

// Ledger is the one port that appends evidence. storage.LedgerWriter is the real one.
type Ledger interface {
	Append(ctx context.Context, attemptID string, e evidence.Entry) error
}

// Sandboxes is the tool sandbox of an attempt. *sandbox.Engine is the real one.
type Sandboxes interface {
	Start(ctx context.Context, req sandbox.Request) (*sandbox.Sandbox, error)
	Exec(ctx context.Context, sb *sandbox.Sandbox, argv ...string) (sandbox.Result, error)
	// VerifyCommit checks that the worktree is exactly the commit: the check of row 7 made
	// against the final commit. A worktree that differs is an error that is
	// sandbox.ErrWorktreeDiffers.
	VerifyCommit(ctx context.Context, sb *sandbox.Sandbox, commit string) error
	// ExecBounded runs a product tool's spec in the sandbox: the exact environment, a timeout that
	// kills the container, and an output cap (the exec path).
	ExecBounded(ctx context.Context, sb *sandbox.Sandbox, spec sandbox.ExecSpec) (sandbox.ExecResult, error)
	Destroy(ctx context.Context, sb *sandbox.Sandbox) error
	Leftovers(ctx context.Context, attemptID string) ([]string, error)
	// Remove is the one cleanup tool: it runs one removal command and logs its actor.
	Remove(ctx context.Context, attemptID string, args ...string)
	// Orphans lists the attempt ids that labelled objects exist for. It says nothing about
	// whose they are: the engine decides that from its own database.
	Orphans(ctx context.Context) ([]string, error)
	// CleanupAttempt removes every object that carries the attempt's label, through Remove.
	CleanupAttempt(ctx context.Context, attemptID string) error
	// Snapshot takes the candidate snapshot of the final commit from the attempt's worktree. A
	// snapshot that is not exactly the commit's files is an error that is sandbox.ErrSnapshotRefused.
	Snapshot(ctx context.Context, sb *sandbox.Sandbox, commit string) (sandbox.Snapshot, error)
	// DestroySnapshot removes the attempt's snapshot (and its verifier container) through Remove
	// and checks that it is gone.
	DestroySnapshot(ctx context.Context, attemptID string) error
	// Snapshots lists the attempt ids that snapshot volumes are labelled for.
	Snapshots(ctx context.Context) ([]string, error)
	// Transfer copies the accepted commit's objects out of a phase's worktree into its transfer
	// volume, before its teardown, when another phase follows it.
	Transfer(ctx context.Context, sb *sandbox.Sandbox, commit string) (sandbox.Transfer, error)
	// DestroyTransfer removes a predecessor's transfer through Remove and checks it is gone.
	DestroyTransfer(ctx context.Context, predecessor string) error
	// TransferVolumes lists the transfer volume of each predecessor attempt, for the recovery at
	// start; what resolves to no single attempt is named in a *sandbox.UnresolvedTransfersError.
	TransferVolumes(ctx context.Context) (map[string]string, error)
	// Landing copies a targeted task's final commit objects out of its final phase's worktree into the
	// landing volume uw-<attempt>-landing, before its teardown.
	Landing(ctx context.Context, sb *sandbox.Sandbox, commit string) (sandbox.Landing, error)
	// LandingVolumes lists the landing volume of each attempt, for the listing at start; what
	// resolves to no single attempt is named in a *sandbox.UnresolvedLandingsError.
	LandingVolumes(ctx context.Context) (map[string]string, error)
	// DestroyLanding removes an attempt's landing volume through Remove and checks it is gone.
	DestroyLanding(ctx context.Context, attempt string) error
	// CollectReview runs one single-use review container on an attempt's landing volume. Only the
	// collector command's own outcome is a result; anything else is a sandbox.ErrReviewNotCollected.
	CollectReview(ctx context.Context, req sandbox.ReviewRequest) (sandbox.ReviewResult, error)
	// RecoverReviews removes this instance's leftover review containers at start and reports any
	// other.
	RecoverReviews(ctx context.Context, instance string) ([]string, error)
	// RecoverTargetReads removes this instance's leftover target read containers at start and reports
	// any other (wired).
	RecoverTargetReads(ctx context.Context, instance string) ([]string, error)
	// RecoverLandsAndExports removes this instance's leftover land and export containers at start, a
	// running one only after its Created time plus its limit, and reports any other.
	RecoverLandsAndExports(ctx context.Context, instance string) ([]string, error)
}

// ReviewWriter is the one port that writes review artifacts, as uw_ledger.
// *storage.ReviewArtifactWriter is the real one; an existing artifact is
// storage.ErrReviewArtifactExists.
type ReviewWriter interface {
	Write(ctx context.Context, a storage.ReviewArtifact) error
}

// Verifier judges a settled attempt and writes its one verdict. *verifier.Verifier is the real one.
// It returns an error only when no verdict was written.
type Verifier interface {
	Verify(ctx context.Context, attemptID string) (storage.Verdict, error)
}

// VerdictReads is the settled side's read of verdicts that the recovery needs (63c 2-3).
// *storage.SettledReader is the real one.
type VerdictReads interface {
	// Unverified lists the settled attempts with a candidate-snapshot entry and no verdict.
	Unverified(ctx context.Context) ([]string, error)
	// Verdict reads an attempt's verdict, or storage.ErrNoVerdict.
	Verdict(ctx context.Context, attemptID string) (storage.StoredVerdict, error)
	// Ledger reads a settled attempt's evidence: the brief's predecessors.
	Ledger(ctx context.Context, attemptID string) ([]storage.LedgerRecord, error)
	// Phases lists a task's settled attempts in ordinal order with their verdicts' outcomes: what Run
	// derives the task's workflow position from.
	Phases(ctx context.Context, taskID string) ([]position.Phase, error)
	// PassedTasks lists the tasks whose last settled phase succeeded with a passing verdict: the ones
	// the recovery at start derives, to log the interrupted ones.
	PassedTasks(ctx context.Context) ([]string, error)
	// Attempt reads a settled attempt (its task), or storage.ErrNotSettled.
	Attempt(ctx context.Context, attemptID string) (storage.SettledAttempt, error)
	// ReviewArtifact reads a settled attempt's review artifact, or storage.ErrNoReviewArtifact.
	ReviewArtifact(ctx context.Context, attemptID string) (storage.StoredReviewArtifact, error)
	// TaskLanding reads whether a stored task has a landing target, or storage.ErrTaskNotFound (2A:
	// the provenance of a landing volume).
	TaskLanding(ctx context.Context, taskID string) (bool, error)
	// TaskBase reads a stored task's base commit, or storage.ErrTaskNotFound: the recorded base of a
	// review collected at start.
	TaskBase(ctx context.Context, taskID string) (string, error)
	// TaskInput reads a stored task's input, nil for none, or storage.ErrTaskNotFound: what the
	// recovery at start selects the task's product from.
	TaskInput(ctx context.Context, taskID string) ([]byte, error)
	// TaskDecision reads the decision of a task, or storage.ErrNoDecision (what the owner's decision
	// makes of a landing volume at start).
	TaskDecision(ctx context.Context, taskID string) (storage.StoredDecision, error)
	// LandingResult reads a decision's terminal landing result, or storage.ErrNoLandingResult.
	LandingResult(ctx context.Context, decisionID string) (storage.StoredLandingResult, error)
}

// ErrNotRunnable is a task whose derived position has no step to start: it failed, it is complete,
// or its last phase waits for its verdict.
var ErrNotRunnable = errors.New("the task has no step to start")

// Exclusion is the process-wide exclusion: a session lock on the engine's database, taken once at
// start on a dedicated connection and held for the life of the process. storage.EngineLock is the
// real one. Acquire returns storage.ErrEngineRunning when another engine holds it.
type Exclusion interface {
	Acquire(ctx context.Context) error
	Release(ctx context.Context)
}

// OpenAttempt is an attempt of the engine's own database that was never settled.
type OpenAttempt = storage.OpenAttempt

// Attempts reads the open attempts of the engine's own database: the only ones this engine may
// recover. storage.EngineStore is the real one.
type Attempts interface {
	OpenAttempts(ctx context.Context) ([]OpenAttempt, error)
}

// Config holds every port and setting of an Engine; New refuses a missing one.
type Config struct {
	Docker       sandbox.Docker
	Streamer     Streamer
	Store        Store
	Sequencer    Sequencer // the Planner sequencer's ports; the zero value refuses an entry try
	Rebuilds     Rebuilds  // lanes B (rebuild.go): the rebuild's ports; the zero value refuses a rebuild
	Ledger       Ledger
	Exclusion    Exclusion
	Attempts     Attempts
	Sandboxes    Sandboxes
	Verifier     Verifier     // judges every settled attempt
	VerdictReads VerdictReads // the recovery's read of verdicts (63c 2-3) and Run's read of a task's phases
	Reviews      ReviewWriter // the one review artifact write port
	// Targets is the task-start read of an S2 target ref. Only a process that configures a project volume has one; an S2
	// submission without it is refused.
	Targets TargetReader
	// Landing: the settled reads of a decision and its result, the project writer and the one
	// landing-result write port. Land refuses unless all three and Targets are set.
	LandingReads   LandingReads
	Lander         Lander
	LandingResults LandingResults
	// Exporter is the owner's read-only export of a landed decision; Export refuses unless it and LandingReads are set.
	Exporter Exporter
	// Backups makes the landing backup before a land writes; nil refuses every writing land.
	Backups LandingBackups
	// Products is the set a task's product is selected from by its input; nil is {Product}.
	Products, Stored product.Set // Stored: also of a stored task, never of a new one (SelectStored)
	// Product is the product this engine runs: its tools run on the final commit and its gates judge
	// their results. Only the binary chooses it.
	Product product.Product
	Checker sandbox.MountChecker
	Log     io.Writer // every removal and kill is logged here, with its actor
	Runtime Runtime   // the agent CLI of this engine process
	// SelfDigest reads the engine binary's SHA-256 once, first at Start: composed as selfdigest.Read, never configured.
	SelfDigest    func() (string, error)
	Extra         []RuntimeImages // The extra runtime with its images; nil runs only Runtime
	IdentityImage string
	ProxyImage    string
	SandboxImage  string // the image the sandbox engine runs; the create check compares a profile's approved image with it
	Model         string // an exact full ID of the approved catalog
	MaxTurns      int
	Slots         int    // the execution slots (lanes B, dispatch.go): 0 is 1, at most storage.MaxSlots
	Instance      string // this engine's name in the attempt record

	// Dynamic is the dynamic sandbox of this engine (dynenv.go): nil keeps the fixed sandbox image for every task.
	Dynamic  *Dynamic
	DepsLock DepsLockPorts // the lock run and its commit helper of a dependency change (depslock_ports.go): a port left nil refuses the task by name

	// Inspect, when set, is called once the run is judged and before the teardown, with the sandbox still alive (the end-to-end suite looks at the worktree there).
	Inspect func(ctx context.Context, sb *sandbox.Sandbox)

	PollEvery    time.Duration // default 200ms
	ReadyTimeout time.Duration // default 30s
	RunTimeout   time.Duration // default 15m
	// VerifyTimeout bounds the verifier of one attempt, which is not bound to the caller's context:
	// its verdict is final (63d). Default 15m, including the observer's timeout and a five-minute
	// margin.
	VerifyTimeout time.Duration
	// ExistenceRetryWait: the wait between two tries of the existence query after a failed create; zero is sandbox's.
	ExistenceRetryWait time.Duration
	Open               OpenRuntime // set on a server with an open project
}

// Engine runs attempts, one at a time.
type Engine struct {
	cfg  Config
	busy slotSet // the execution slots taken (dispatch.go)

	startOnce sync.Once
	startErr  error
	unknown   []string  // labelled attempts that are not open in this database (reported, never removed)
	work      workTasks // the work items' tasks that run here, and their creates that are not settled
	locked    atomic.Bool
	binary    string // the engine binary's digest, read once by start; "" until then
	// startStep is the product's start step resolved against the owner's list; nil: none.
	startStep *product.StartSpec

	// Lifecycle: the exclusion lasts as long as the engine can touch anything. Start and Run are
	// counted while they work; Close refuses new ones, waits for the counted ones and only then
	// releases the lock.
	mu       sync.Mutex
	closing  bool
	active   int
	idle     chan struct{} // closed once closing and nothing is active
	idleDone bool
	retained bool // a Close ran out of time with work alive: the lock stays until the process ends
	released bool
}

// Task is what an attempt works on: the stored task id, its source (the project checkout or, under
// S2, the project volume and its target ref), its base commit, and the instruction that becomes the
// prompt. ProductInput is the task's stored product input, nil for none: the engine alone derives
// each phase's write paths from it.
type Task struct {
	ID, ProjectDir, BaseCommit, Instruction string
	ProjectVolume, TargetRef                string
	ProductInput                            []byte
	// Landing says the task has a landing target: its final phase leaves its landing volume; the stored task's, for every
	// phase.
	Landing bool
	// base is the task's recorded base commit, for every phase: a later phase's BaseCommit is its
	// predecessor's final commit, where its work starts, but the review of the final candidate is the diff
	// from the task's base, the one the review trigger requires. Only the review reads it; Run and Submit
	// take it from BaseCommit, Continue from the store.
	base    string
	slot    int            // the execution slot its attempts open on (lanes B, dispatch.go); 0 is slot 1
	rebuild *rebuildSource // a rebuild task's source candidate (lanes B, rebuild_run.go); nil for every other task

	// project is the project's name, set by Submit, for the dynamic sandbox's cache volume (dyntask.go).
	project string
}

// Outcome is the settled result of an attempt.
type Outcome struct {
	AttemptID   string
	Step        int    // the workflow step the attempt ran, from 1
	Status      string // succeeded | failed | errored
	Reason      string
	Model       string
	FinalCommit string
	Verdict     streamwatch.Verdict
	// Judgment is the verifier's verdict, written after settlement; nil when none was written. It
	// never changes Status (63e).
	Judgment *storage.Verdict
	// JudgmentProblem says why no verdict was written, or that the snapshot could not be
	// destroyed after it; "" when neither happened.
	JudgmentProblem string
	// TransferProblem says why the transfers of a workflow that ended could not all be
	// destroyed; "" when they were, or when there were none to destroy.
	TransferProblem string
	// Preparation is the measured source preparation of an S2 attempt; nil for a host-source attempt
	// or one whose preparation did not finish.
	Preparation *Preparation
}

// New returns an engine over the given ports. Every port is required: a nil one is an
// error here, never a TODO at run time.
func New(c Config) (*Engine, error) {
	for _, p := range []struct {
		name string
		nil  bool
	}{
		{"Docker", c.Docker == nil}, {"Streamer", c.Streamer == nil}, {"Store", c.Store == nil},
		{"Ledger", c.Ledger == nil}, {"Exclusion", c.Exclusion == nil}, {"Attempts", c.Attempts == nil}, {"Sandboxes", c.Sandboxes == nil}, {"Verifier", c.Verifier == nil}, {"VerdictReads", c.VerdictReads == nil}, {"Reviews", c.Reviews == nil}, {"Log", c.Log == nil}, {"Runtime", c.Runtime == nil}, {"SelfDigest", c.SelfDigest == nil},
		{"IdentityImage", c.IdentityImage == ""}, {"ProxyImage", c.ProxyImage == ""}, {"Instance", c.Instance == ""},
		{"MaxTurns", c.MaxTurns < 1},
	} {
		if p.nil {
			return nil, fmt.Errorf("engine: %s is not set", p.name)
		}
	}
	if err := product.Check(c.Product, coreKinds); err != nil {
		return nil, fmt.Errorf("engine: Product: %w", err)
	}
	startStep, err := resolveStart(c.Product)
	if err != nil {
		return nil, fmt.Errorf("engine: Product: %w", err)
	}
	for i, p := range c.Products {
		s, err := resolveStart(p)
		if err == nil {
			err = product.Check(p, coreKinds)
		}
		if err == nil && !(p.Open && s == nil) && ((s == nil) != (startStep == nil) || s != nil && s.Name != startStep.Name) {
			err = errors.New("another start step than Product")
		}
		if err != nil {
			return nil, fmt.Errorf("engine: product %d of the set: %w", i+1, err)
		}
	}
	if err := errors.Join(checkRuntimes(runtimesOf(c), c.Model), checkSlots(c.Slots), checkRebuilds(c.Rebuilds), checkDepsLocks(c)); err != nil {
		return nil, err
	}
	c.PollEvery = orDuration(c.PollEvery, 200*time.Millisecond)
	c.ExistenceRetryWait = orDuration(c.ExistenceRetryWait, sandbox.ExistenceRetryWait)
	c.ReadyTimeout = orDuration(c.ReadyTimeout, 30*time.Second)
	c.RunTimeout = orDuration(c.RunTimeout, DefaultRunTimeout)
	c.VerifyTimeout = orDuration(c.VerifyTimeout, DefaultVerifyTimeout)
	return &Engine{cfg: c, idle: make(chan struct{}), startStep: startStep}, nil
}

// resolveStart is the product's start step against the owner's list, or nil for a product with
// none.
func resolveStart(p product.Product) (*product.StartSpec, error) {
	spec, ok, err := p.StartSpec()
	if err != nil || !ok {
		return nil, err
	}
	return &spec, nil
}

// The engine's default deadlines. The agent's run gets DefaultRunTimeout. A verification gets
// DefaultVerifyTimeout, which holds the re-run of the product's tool and, after it, five minutes
// for the verifier container's start, the snapshot digest and the teardown, so a re-run that
// reaches its own timeout is recorded as timed out (the relation is pinned where the product
// defines its tool's timeout).
const (
	DefaultRunTimeout    = 15 * time.Minute
	DefaultVerifyTimeout = 15 * time.Minute
)

func orDuration(d, def time.Duration) time.Duration {
	if d == 0 {
		return def
	}
	return d
}

// attempt is the engine's own state of one run (data-flow contract, row 6).
type attempt struct {
	id   string
	task Task
	step int // the workflow step it runs, from 1
	prod product.Product
	sel  selection // what it runs with, loaded by execute's first step
	// A successor phase: the predecessor whose transfer its worktree comes from, and the snapshot digest of that
	// predecessor's passing verdict its starting tree must have (the binding condition).
	from, bind  string
	sb          *sandbox.Sandbox
	owned       []ownedObject // what this attempt created, in creation order
	preparation *Preparation  // the S2 source preparation, measured
	preamble    string        // the product's text before the instruction, built with the brief

	verdict          streamwatch.Verdict
	setup            *SetupRecord // the runtime's record of the CLI's setup, read when the run has ended
	killed, timedOut bool
	static           bool  // a later phase of a task that started static: the product as it is, on the fixed image (dynphase_off.go)
	ctxEnd           error // the caller's context ended during the run
	exit             int
	decisions        []proxy.Decision
	conns            []toolserver.Connection

	reason        string // why the run did not succeed ("" while it is clean)
	errored       bool   // an infrastructure problem, not a judgment of the run
	finalCommit   string
	toolRuns      []toolRun             // the product's tools run on the final commit, in order, as far as they ran
	patch         *patchEntry           // the final commit's patch against the base, kept if the attempt fails
	snapshotTried bool                  // a snapshot was attempted, so the teardown makes sure it is gone
	landed        bool                  // the landing volume was populated
	review        *sandbox.ReviewResult // the final outcome of its review's collection
	snapshot      *sandbox.Snapshot     // the checked candidate snapshot (data-flow contract row 31)
	explained     *changeNote           // the final commit's change and the product's note on it
	records       []product.Record      // the entries appended before the agent, with their identities
	// dyn is the dynamic sandbox's image and cache of this attempt, nil when the task runs the server's image.
	dyn    *DynEnv
	joined string // the project's container of an open turn (open_turn.go), "" for an attempt of a task
}

// toolRun is one product tool's recorded run on the final commit.
type toolRun struct {
	tool   product.Tool
	out    product.Output
	stdout []byte // the run's kept standard output, for the product's observation
}

type ownedObject struct{ kind, name string } // kind: container | network

func (a *attempt) own(kind, name string) { a.owned = append(a.owned, ownedObject{kind, name}) }

// fail records why the run failed (the first reason wins).
func (a *attempt) fail(format string, args ...any) {
	if a.reason == "" {
		a.reason = fmt.Sprintf(format, args...)
	}
}

// problem records an infrastructure problem: the attempt is settled errored.
func (a *attempt) problem(format string, args ...any) {
	a.errored = true
	msg := fmt.Sprintf(format, args...)
	if a.reason == "" {
		a.reason = msg
	} else {
		a.reason += "; " + msg
	}
}

func (e *Engine) logf(format string, args ...any) { fmt.Fprintf(e.cfg.Log, format+"\n", args...) }

func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
}

// Run runs one attempt of the task to its end and settles it. It returns an error only
// when the attempt could not be opened (storage.ErrAttemptOpen while another is open) or
// could not be settled. A run that fails or errors is a settled Outcome, not an error.
func (e *Engine) Run(ctx context.Context, task Task) (Outcome, error) {
	_, hold, err := e.beginTask(ctx, task)
	if err != nil {
		return Outcome{}, err
	}
	defer hold.release()
	task.base, task.slot = task.BaseCommit, hold.n
	return e.workflow(ctx, task, nil)
}

// runOpened runs an attempt the database has opened to its end and settles it.
func (e *Engine) runOpened(ctx context.Context, a *attempt) (Outcome, error) {
	e.run(ctx, a) // execute, or a rebuild's replay (rebuild_run.go)
	e.collectProxyLog(ctx, a)
	e.collectToolServerLog(ctx, a)
	e.probe(ctx, a) // the isolation probes: only the e2e build has them
	e.inspect(ctx, a)
	e.takeSnapshot(ctx, a)
	e.transferOut(ctx, a)
	e.landingOut(ctx, a)
	e.collectReview(ctx, a)
	e.teardown(ctx, a)
	out, err := e.settle(ctx, a)
	if err != nil {
		return out, err
	}
	out.Step = a.step
	e.crashAt(crashAfterSettle, a.step) // the e2e build's W7 hook only (68a case 2)
	e.writeReview(ctx, a)
	e.judge3(ctx, a, &out)
	e.crashAt(crashAfterVerdict, a.step) // the e2e build's W7 hook only (68a case 3)
	if a.landed {
		lctx, cancel := detached(ctx)
		defer cancel()
		e.decideLanding(lctx, a.id, sandbox.LandingVolume(a.id))
	}
	return out, nil
}

// transferOut copies the accepted commit's objects into the phase's transfer volume, before its
// teardown, when another phase follows and the phase can pass: its tools ran on its final commit
// and its snapshot was taken, with no failure. A failed transfer errors the phase: a partial copy
// is never eligible.
func (e *Engine) transferOut(ctx context.Context, a *attempt) {
	if a.step >= len(a.prod.Workflow) || a.snapshot == nil || a.reason != "" || a.errored {
		return
	}
	if _, err := e.cfg.Sandboxes.Transfer(ctx, a.sb, a.finalCommit); err != nil {
		a.problem("transfer: %v", err)
	}
}

// landingOut copies the final commit's objects into the landing volume of a targeted task's final
// phase, before its teardown, when the phase can pass, as transferOut does. A task without a target
// makes none. A failed copy errors the phase: a partial volume is never a candidate, and Landing
// destroys what it created.
func (e *Engine) landingOut(ctx context.Context, a *attempt) {
	if !a.task.Landing || a.step < len(a.prod.Workflow) || a.snapshot == nil || a.reason != "" || a.errored {
		return
	}
	if _, err := e.cfg.Sandboxes.Landing(ctx, a.sb, a.finalCommit); err != nil {
		a.problem("landing: %v", err)
		return
	}
	a.landed = true
}

// judge3 runs the independent verifier on the settled attempt: inside Run, so under the engine
// lock, and counted, so Close waits for it. Then the snapshot, if one was tried, is destroyed
// through the one cleanup tool. With no verdict written the snapshot is kept: the recovery at the
// next start verifies the attempt from it (63c-2).
func (e *Engine) judge3(ctx context.Context, a *attempt, out *Outcome) {
	vctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e.verifyTimeout(a))
	defer cancel()
	v, err := e.cfg.Verifier.Verify(vctx, a.id)
	if err != nil {
		out.JudgmentProblem = err.Error()
		e.logf("verify (actor: engine): attempt %s has no verdict: %v; its snapshot is kept for the recovery", a.id, err)
		return
	}
	out.Judgment = &v
	if !a.snapshotTried {
		return
	}
	dctx, dcancel := detached(ctx)
	defer dcancel()
	if err := e.cfg.Sandboxes.DestroySnapshot(dctx, a.id); err != nil {
		out.JudgmentProblem = fmt.Sprintf("destroy the snapshot after the verdict: %v", err)
		e.logf("verify (actor: engine): attempt %s: %s", a.id, out.JudgmentProblem)
	}
}

// Start is the engine's start-up, once per engine and before the first attempt is opened (Run calls
// it, and so may a caller that wants the recovery without an attempt): take the exclusion (a second
// engine on the same database is refused here, before it touches a container or a row), then
// recover. A failure is remembered and refuses every attempt, because a new attempt must not start
// over an orphan.
func (e *Engine) Start(ctx context.Context) error {
	if err := e.enter(); err != nil {
		return err
	}
	defer e.leave()
	return e.wakeAfter(e.start(ctx))
}

// binaryDigest is the form of the engine binary's digest.
var binaryDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// BinaryDigest is the running engine binary's digest, read once at start; "" before a start that
// read it.
func (e *Engine) BinaryDigest() string {
	if e.startErr != nil {
		return ""
	}
	return e.binary
}

// start is Start for a caller that already counts itself as active (Run).
func (e *Engine) start(ctx context.Context) error {
	e.startOnce.Do(func() {
		// The binary's digest, before the engine accepts any work. An unreadable binary means the engine
		// does not start.
		binary, err := e.cfg.SelfDigest()
		if err == nil && !binaryDigest.MatchString(binary) {
			err = fmt.Errorf("%q is not a sha256 digest", binary)
		}
		if err != nil {
			e.startErr = fmt.Errorf("engine: the binary digest: %w", err)
			return
		}
		e.binary = binary
		sctx, cancel := detached(ctx)
		defer cancel()
		if err := e.cfg.Exclusion.Acquire(sctx); err != nil {
			e.startErr = fmt.Errorf("engine: exclusion: %w", err)
			return
		}
		e.locked.Store(true)
		if err := e.recoverOrphans(sctx); err != nil {
			e.startErr = fmt.Errorf("engine: recover orphans: %w", err)
			return
		}
		// 63c 2-3 under the lock, before any new attempt. The verifier has its own deadline.
		vctx, vcancel := context.WithTimeout(context.WithoutCancel(ctx), e.recoveryVerifyTimeout())
		defer vcancel()
		if err := e.recoverVerdicts(vctx); err != nil {
			e.startErr = fmt.Errorf("engine: recover the unjudged attempts: %w", err)
			return
		}
		// Reverification can outlive the orphan recovery's deadline. Give transfer recovery
		// its own existing cleanup bound, still under the same engine lock.
		tctx, tcancel := detached(ctx)
		defer tcancel()
		if err := e.recoverTransfers(tctx); err != nil {
			e.startErr = fmt.Errorf("engine: recover the transfers: %w", err)
			return
		}
		// This instance's leftover review containers, then the reviews a crash left uncollected, before
		// the landing volumes are decided.
		if err := e.recoverReviews(tctx); err != nil {
			e.startErr = fmt.Errorf("engine: recover the review containers: %w", err)
			return
		}
		if _, err := e.cfg.Sandboxes.RecoverTargetReads(tctx, e.cfg.Instance); err != nil {
			e.startErr = fmt.Errorf("engine: recover the target read containers: %w", err)
			return
		}
		// This instance's leftover land and export containers, before any landing or export; a running
		// one is waited for until its own limit, never killed before it.
		if _, err := e.cfg.Sandboxes.RecoverLandsAndExports(tctx, e.cfg.Instance); err != nil {
			e.startErr = fmt.Errorf("engine: recover the land and export containers: %w", err)
			return
		}
		e.collectPendingReviews(tctx)
		if err := e.listLandings(tctx); err != nil {
			e.startErr = fmt.Errorf("engine: list the landing volumes: %w", err)
		}
	})
	return e.startErr
}

// recoverOrphans is the crash recovery. With the exclusion held, every open attempt of this
// engine's own database belongs to an earlier instance that is gone: its objects are removed by
// label through the one cleanup tool and the attempt is settled errored with the reason. A labelled
// object whose attempt is not open in this database (another database's attempt on the same daemon,
// or one already settled) is reported and never removed. One failure does not stop the others; all
// are reported.
func (e *Engine) recoverOrphans(ctx context.Context) error {
	open, err := e.cfg.Attempts.OpenAttempts(ctx)
	if err != nil {
		return fmt.Errorf("read the open attempts: %w", err)
	}
	labelled, err := e.cfg.Sandboxes.Orphans(ctx)
	if err != nil {
		return err
	}
	var failed []error
	mine := map[string]bool{}
	for _, o := range open {
		mine[o.ID] = true
		if err := e.recoverOneWithin(ctx, o); err != nil {
			failed = append(failed, fmt.Errorf("orphan attempt %s: %w", o.ID, err))
		}
	}
	for _, id := range labelled {
		if !mine[id] {
			e.unknown = append(e.unknown, id)
			e.logf("recover (actor: engine): unknown labelled attempt %s is not open in this database; not removed", id)
		}
	}
	return errors.Join(failed...)
}

// recoverVerdicts recovers the verdicts. (2) Each settled attempt with a candidate-snapshot entry
// and no verdict is verified again: the verifier checks the snapshot (63a), so a changed or missing
// one gives "error"; then its snapshot is destroyed. (3) Each remaining snapshot whose attempt has
// a verdict is destroyed. A snapshot with no verdict is not this recovery's (the open attempts'
// were destroyed by 63c-1): it is reported and never removed. (4) An attempt settled before step 3
// has no entry and no snapshot, so nothing here touches it. A failure stops the engine before any
// attempt; all are reported.
func (e *Engine) recoverVerdicts(ctx context.Context) error {
	ids, err := e.cfg.VerdictReads.Unverified(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, id := range ids {
		// A leftover verifier container goes first. Each attempt is re-verified and its snapshot
		// destroyed within its own VerifyTimeout (lanes B: a restart after two live attempts re-verifies
		// both; recovery_deadlines.go).
		if err := e.reverifyWithin(ctx, id); err != nil {
			failed = append(failed, fmt.Errorf("attempt %s: %w", id, err))
		}
	}
	if len(failed) > 0 {
		return errors.Join(failed...)
	}
	// The snapshot sweep has its own clean-up bound, counted after the re-verifications.
	ctx, cancel := detached(ctx)
	defer cancel()
	snaps, err := e.cfg.Sandboxes.Snapshots(ctx)
	if err != nil {
		return err
	}
	for _, id := range snaps {
		_, err := e.cfg.VerdictReads.Verdict(ctx, id)
		switch {
		case errors.Is(err, storage.ErrNoVerdict):
			e.unknown = append(e.unknown, id)
			e.logf("recover (actor: engine): snapshot of attempt %s has no verdict in this database; not removed", id)
		case err != nil:
			failed = append(failed, fmt.Errorf("snapshot of attempt %s: %w", id, err))
		default:
			if err := e.cfg.Sandboxes.DestroySnapshot(ctx, id); err != nil {
				failed = append(failed, fmt.Errorf("snapshot of attempt %s: %w", id, err))
			}
		}
	}
	return errors.Join(failed...)
}

const orphanReason = "the attempt was open when an earlier engine instance died; its objects were removed and it was closed by the recovery at start"

func (e *Engine) recoverOne(ctx context.Context, o OpenAttempt) error {
	if err := e.cfg.Sandboxes.CleanupAttempt(ctx, o.ID); err != nil {
		return err
	}
	// 63c-1: an open attempt's snapshot, if it has one, goes with it.
	if err := e.cfg.Sandboxes.DestroySnapshot(ctx, o.ID); err != nil {
		return err
	}
	st := storage.Settlement{AttemptID: o.ID, TaskID: o.TaskID, Model: e.orphanModel(ctx, o.ID), Status: "errored", Reason: orphanReason, Cause: causeRestart}
	if err := e.cfg.Store.Settle(ctx, st); err != nil {
		return fmt.Errorf("close it as errored: %w", err)
	}
	e.logf("recover (actor: engine): recovered orphan attempt %s of task %s", o.ID, o.TaskID)
	return nil
}

// Unknown lists the labelled attempts found at start that are not open in this engine's database,
// and the transfer volumes it cannot place. They are reported, never removed.
func (e *Engine) Unknown() []string { return slices.Clone(e.unknown) }

// execute builds the topology in order and runs the identity container to its end under the event
// watch. A step that fails ends the run as errored.
func (e *Engine) execute(ctx context.Context, a *attempt) {
	for _, step := range []struct {
		name string
		do   func(context.Context, *attempt) error
	}{
		{"selection", e.loadSelection}, {"toolchain", e.loadToolchain}, {"network", e.createNetwork}, {"proxy", e.startProxy}, {"sandbox", e.startSandbox},
		{"toolchain record", e.recordToolchain}, {"installed runner", e.checkRunner}, {"observer pin", e.buildPin}, {"start tree", e.recordStartTree}, {"brief", e.recordBrief}, {"identity", e.startIdentity}, {"follow", e.follow},
	} {
		if err := step.do(ctx, a); err != nil {
			a.setUpFailed(ctx, step.name, err)
			return
		}
	}
	e.judge(ctx, a)
}

func (e *Engine) runTimeout(a *attempt) time.Duration {
	return orDuration(a.prod.RunTimeout, e.cfg.RunTimeout)
}

// follow reads every event of the identity container's stream through the watch. The first violation kills the identity
// and sandbox containers on the spot. A4r2: the run is capped by the product's RunTimeout, zero keeping the engine's.
// (checked)
func (e *Engine) follow(ctx context.Context, a *attempt) error {
	runCtx, cancel := context.WithTimeout(ctx, e.runTimeout(a))
	defer cancel()
	rd, err := e.cfg.Streamer.Follow(runCtx, IdentityName(a.id))
	if err != nil {
		return err
	}
	defer rd.Close()
	stop := context.AfterFunc(runCtx, func() { _ = rd.Close() })
	defer stop()
	v, err := a.runtime().Watch(rd, a.sel.model, func(streamwatch.Violation) { e.kill(ctx, a, "the event watch fired") })
	a.verdict = v
	if v.Violation == nil && runCtx.Err() != nil {
		a.timedOut = true
		a.ctxEnd = ctx.Err()
		e.kill(ctx, a, "the run timed out")
		return nil
	}
	return err
}

// kill stops the identity and sandbox containers of the attempt at once.
func (e *Engine) kill(ctx context.Context, a *attempt, why string) {
	kctx, cancel := detached(ctx)
	defer cancel()
	a.killed = true
	for _, c := range []string{IdentityName(a.id), sandbox.NewSpec(a.id, "").ContainerName()} {
		e.logf("kill (actor: engine, attempt %s, %s): docker kill %s", a.id, why, c)
		_, _ = e.cfg.Docker.Run(kctx, nil, "kill", c)
	}
}

// judge decides, once the stream has ended, whether the run succeeded: no violation, a
// clean result event, a zero exit code and a commit on top of the base commit.
func (e *Engine) judge(ctx context.Context, a *attempt) {
	a.setup = a.runtime().Setup(func() string {
		res, _ := e.cfg.Docker.Run(ctx, nil, "logs", IdentityName(a.id))
		return res.Stderr
	})
	if a.killed && a.verdict.Violation == nil {
		if a.ctxEnd != nil {
			a.fail("the context of the run ended (%v) and the attempt was killed", a.ctxEnd)
		} else {
			a.fail("the run exceeded %v and was killed", e.runTimeout(a))
		}
		return
	}
	if v := a.verdict.Violation; v != nil {
		a.fail("watch: %s: %s", v.Reason, v.Detail)
		return
	}
	if a.setup != nil && a.setup.Problem != "" {
		a.fail("setup: %s", a.setup.Problem)
		return
	}
	if err := e.readExit(ctx, a); err != nil {
		a.problem("identity exit code: %v", err)
		return
	}
	switch v := a.verdict; {
	case v.InitTools == nil && !v.Started:
		a.fail("the CLI never reported its tools or its start%s", e.stderrTail(ctx, a))
	case a.exit != 0:
		a.fail("the CLI exited with exit code %d%s%s", a.exit, e.resultCause(a), e.stderrTail(ctx, a))
	case v.Result == nil:
		a.fail("the CLI ended without a result event%s", e.stderrTail(ctx, a))
	case v.Result.IsError:
		a.fail("the CLI reported an error result (%s)%s", v.Result.Subtype, e.stderrTail(ctx, a))
	default:
		if err := e.faultAfterAgent(ctx, a); err != nil { // the e2e build's W row hook only
			a.problem("%v", err)
			return
		}
		e.readCommit(ctx, a)
		if a.finalCommit != "" && e.depsLock(ctx, a) {
			e.runTools(ctx, a)
		}
	}
}

func (e *Engine) readExit(ctx context.Context, a *attempt) error {
	res, err := e.docker(ctx, "inspect", "--format", "{{.State.ExitCode}}", IdentityName(a.id))
	if err != nil {
		return err
	}
	a.exit, err = strconv.Atoi(strings.TrimSpace(res.Stdout))
	return err
}

// stderrTail is the end of the CLI's own error output, for the reason of a failed run.
func (e *Engine) stderrTail(ctx context.Context, a *attempt) string {
	res, _ := e.cfg.Docker.Run(ctx, nil, "logs", IdentityName(a.id))
	tail := strings.TrimSpace(res.Stderr)
	if len(tail) > 400 {
		tail = tail[len(tail)-400:]
	}
	if tail == "" {
		return ""
	}
	return ": " + tail
}

// resultCause is the kept result's bounded fields for a nonzero exit (the ATDD pilot). Only Claude's
// error_max_turns names the engine's --max-turns; a success result contradicts the exit.
func (e *Engine) resultCause(a *attempt) string {
	r := a.verdict.Result
	if r == nil {
		return ""
	}
	f := fmt.Sprintf("is_error %t", r.IsError)
	if r.NumTurns > 0 {
		f += fmt.Sprintf(", num_turns %d", r.NumTurns)
	}
	if s := r.Subtype; s != "" && len(s) <= 64 && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz_.") == "" {
		f = "subtype " + s + ", " + f
	}
	switch {
	case !r.IsError:
		return "; its result event (" + f + ") contradicts the exit code"
	case r.Subtype == "error_max_turns" && a.sel.rt.Runtime.Name() == "claude":
		return fmt.Sprintf("; its result event: %s (the turn limit, --max-turns %d)", f, e.cfg.MaxTurns)
	}
	return "; its result event: " + f
}

// readCommit reads the worktree's HEAD in the sandbox: the run succeeded only if it is a new
// commit that descends from the base commit.
func (e *Engine) readCommit(ctx context.Context, a *attempt) {
	head, err := e.cfg.Sandboxes.Exec(ctx, a.sb, "git", "rev-parse", "HEAD")
	if err != nil {
		a.problem("reading the final commit: %v", err)
		return
	}
	commit := strings.TrimSpace(head.Stdout)
	if commit == a.task.BaseCommit {
		if a.keepsHead() {
			e.logf("attempt %s: keep-head: step %d kept its predecessor's head %s", a.id, a.step, commit)
			a.finalCommit = commit
			return
		}
		a.fail("the agent ended without a commit: the run made no commit on top of the base commit %s%s", a.task.BaseCommit, e.lastWords(ctx, a))
		return
	}
	if _, err := e.cfg.Sandboxes.Exec(ctx, a.sb, "git", "merge-base", "--is-ancestor", a.task.BaseCommit, commit); err != nil {
		a.fail("HEAD %s does not descend from the base commit %s", commit, a.task.BaseCommit)
		return
	}
	a.finalCommit = commit
}

// keepsHead: the product's keep-head step, after the first, may end at its predecessor's head; its gates then
// judge that head, and the lineage gate binds it to the judged snapshot.
func (a *attempt) keepsHead() bool {
	return a.step > 1 && a.step <= len(a.prod.Workflow) && a.prod.KeepHead != "" && a.prod.Workflow[a.step-1].Role == a.prod.KeepHead
}

// runTools runs the product's tools: with the CLI ended and a final commit on top of the base commit (or a keep-head
// step's kept head), the worktree must be exactly that commit (condition a); then the engine runs each tool's fixed
// spec on it through the sandbox's bounded exec path, keeps its result whatever it says, and applies the product's
// gates of its kind. A run with no final commit never gets here.
func (e *Engine) runTools(ctx context.Context, a *attempt) {
	if err := e.cfg.Sandboxes.VerifyCommit(ctx, a.sb, a.finalCommit); err != nil {
		if errors.Is(err, sandbox.ErrWorktreeDiffers) {
			a.fail("the worktree is not exactly the final commit, so the product's tools were not run: %v", err)
		} else {
			a.problem("checking the worktree against the final commit: %v", err)
		}
		return
	}
	step := a.prod.Workflow[a.step-1]
	for _, tool := range a.prod.Tools {
		if !slices.Contains(step.Tools, tool.Name) {
			continue
		}
		res, err := e.cfg.Sandboxes.ExecBounded(ctx, a.sb, tool.SpecFor(a.task.ProductInput, a.runArgs()))
		if err != nil {
			a.problem("product tool %s: %v", tool.Name, err)
			return
		}
		out, err := tool.Result(a.finalCommit, res)
		if err != nil {
			a.problem("product tool %s: %v", tool.Name, err)
			return
		}
		if err := a.decode(tool.Kind, out.Payload); err != nil {
			a.problem("product tool %s: %v", tool.Name, err)
			return
		}
		a.toolRuns = append(a.toolRuns, toolRun{tool: tool, out: out, stdout: res.Stdout})
		for _, g := range a.prod.Gates {
			if g.Kind != tool.Kind || !slices.Contains(step.Gates, g.Name) {
				continue
			}
			if j := g.Judge(product.Evidence{Kind: tool.Kind, Payload: out.Payload, Detail: out.Detail}); !j.Passed {
				a.fail("%s", j.Reason)
			}
		}
		if res.TimedOut {
			a.killed = true // the sandbox exec path killed the container: there is nothing live to inspect
			// A run that was killed never succeeds, whatever the gates said (the first reason wins).
			a.fail("product tool %s timed out after %v and was killed", tool.Name, tool.Timeout)
		}
	}
}

// decode reads a payload with its kind's strict decoder, from the attempt's product.
func (a *attempt) decode(kind string, payload []byte) error {
	for _, k := range a.prod.Kinds {
		if k.Name == kind {
			return k.Decode(payload)
		}
	}
	return fmt.Errorf("kind %q is not registered", kind)
}

// collectProxyLog reads the proxy's decisions before the proxy is destroyed. A log that
// cannot be read is an error of the attempt: evidence is not silently dropped.
func (e *Engine) collectProxyLog(ctx context.Context, a *attempt) {
	if !a.has("container", ProxyName(a.id)) {
		return
	}
	cctx, cancel := detached(ctx)
	defer cancel()
	res, err := e.docker(cctx, "logs", ProxyName(a.id))
	if err != nil {
		a.problem("proxy log: %v", err)
		return
	}
	a.decisions, err = proxy.ParseLog(strings.NewReader(res.Stdout))
	if err != nil {
		a.problem("proxy log: %v", err)
	}
}

// collectToolServerLog reads, before the sandbox is destroyed, every connection the tool server
// saw: the evidence that only the identity's bridge connected. A log that cannot be read errors the
// attempt, as the proxy log does.
func (e *Engine) collectToolServerLog(ctx context.Context, a *attempt) {
	if a.sb == nil {
		return
	}
	cctx, cancel := detached(ctx)
	defer cancel()
	res, err := e.docker(cctx, "logs", a.sb.Container)
	if err != nil {
		a.problem("tool server log: %v", err)
		return
	}
	a.conns, err = toolserver.ParseConnections(strings.NewReader(res.Stdout + "\n" + res.Stderr))
	if err != nil {
		a.problem("tool server log: %v", err)
	}
}

func (a *attempt) has(kind, name string) bool {
	for _, o := range a.owned {
		if o.kind == kind && o.name == name {
			return true
		}
	}
	return false
}

func (e *Engine) inspect(ctx context.Context, a *attempt) {
	if e.cfg.Inspect != nil && a.sb != nil && !a.killed {
		e.cfg.Inspect(ctx, a.sb)
	}
}

// takeSnapshot takes the candidate snapshot of the final commit once the product's tools ran on it.
// An attempt with no final commit, or whose tools did not run on it, gets none. A snapshot that is
// not exactly the commit's files fails the attempt; any other failure errors it.
func (e *Engine) takeSnapshot(ctx context.Context, a *attempt) {
	if a.finalCommit == "" || len(a.toolRuns) == 0 || a.sb == nil {
		return
	}
	// The attempt's own context, as the product's tools: the snapshot never runs past the attempt's
	// deadline, so the reserve before the caller's deadline stays the teardown's. Its cleanup on
	// failure, and the teardown's, are detached.
	a.snapshotTried = true
	snap, err := e.cfg.Sandboxes.Snapshot(ctx, a.sb, a.finalCommit)
	switch {
	case errors.Is(err, sandbox.ErrSnapshotRefused):
		a.fail("candidate snapshot: %v", err)
	case err != nil:
		a.problem("candidate snapshot: %v", err)
	default:
		a.snapshot = &snap
		if err := e.faultSnapshot(ctx, a, snap); err != nil { // the e2e build's W row hook only
			a.problem("candidate snapshot: %v", err)
		}
	}
	e.readChange(ctx, a) // while the worktree lives
}

// teardown destroys what this attempt created, identity first and the sandbox (which
// checks for leftovers) last, then makes sure that nothing carrying the attempt's label is
// left. It is the one place that removes the attempt's objects, and it logs every removal
// with its actor. The session volume is not the attempt's and is never touched.
func (e *Engine) teardown(ctx context.Context, a *attempt) {
	e.readPatch(ctx, a) // the patch of a failed attempt, last while the worktree lives; a passing attempt reads nothing
	tctx, cancel := detached(ctx)
	defer cancel()
	for _, o := range e.removalOrder(a) {
		args := []string{"rm", "--force", o.name}
		if o.kind == "network" {
			args = []string{"network", "rm", o.name}
		}
		e.cfg.Sandboxes.Remove(tctx, a.id, args...) // already gone is fine; the check below is what counts
	}
	if a.sb != nil {
		if err := e.cfg.Sandboxes.Destroy(tctx, a.sb); err != nil {
			a.problem("teardown: %v", err)
		}
	}
	left, err := e.cfg.Sandboxes.Leftovers(tctx, a.id)
	switch {
	case err != nil:
		a.problem("teardown: %v", err)
	case len(left) > 0:
		a.problem("teardown: objects of attempt %s are left: %s", a.id, strings.Join(left, ", "))
	}
	// The snapshot is not the teardown's: it outlives the attempt until the verdict.
}

// removalOrder lists the attempt's own objects: containers (identity, then proxy), then the
// network, which cannot go while a container is on it.
func (e *Engine) removalOrder(a *attempt) []ownedObject {
	var containers, networks []ownedObject
	for i := len(a.owned) - 1; i >= 0; i-- {
		if a.owned[i].kind == "network" {
			networks = append(networks, a.owned[i])
		} else {
			containers = append(containers, a.owned[i])
		}
	}
	return append(containers, networks...)
}

// settle stores the evidence and the settled record. An evidence entry that cannot be
// stored makes the attempt errored, and it is settled all the same: an attempt is never
// left open.
func (e *Engine) settle(ctx context.Context, a *attempt) (Outcome, error) {
	sctx, cancel := detached(ctx)
	defer cancel()
	e.appendEvidence(sctx, a)
	e.checkReported(a)
	e.recordPatch(sctx, a) // last, once the failure is known and before the ledger closes
	status := "succeeded"
	switch {
	case a.errored:
		status = "errored"
	case a.reason != "":
		status = "failed"
	}
	model := a.verdict.Model
	if model == "" {
		model = e.settledModel(a.sel)
	}
	if a.task.rebuild != nil {
		model = storage.RebuildModel // no model ran: the verifier's rebuild model check
	}
	st := storage.Settlement{AttemptID: a.id, TaskID: a.task.ID, Model: model, Status: status, Reason: a.reason, FinalCommit: a.finalCommit, Cause: a.cause()}
	if r := a.verdict.Result; r != nil {
		st.Usage = r.Usage
	}
	if err := e.cfg.Store.Settle(sctx, st); err != nil {
		return Outcome{}, fmt.Errorf("engine: settle attempt %s: %w", a.id, err)
	}
	return Outcome{AttemptID: a.id, Status: status, Reason: a.reason, Model: model, FinalCommit: a.finalCommit, Verdict: a.verdict, Preparation: a.preparation}, nil
}

func (e *Engine) appendEvidence(ctx context.Context, a *attempt) {
	source := "engine"
	if a.prod.RunTimeout != 0 {
		source = "product"
	}
	capEntry, err := evidence.NewEntry(KindRunCap, "run/cap", []byte(fmt.Sprintf(`{"cap":%q,"source":%q}`, e.runTimeout(a).String(), source)))
	if err != nil {
		a.problem("evidence: %v", err)
		return
	}
	if err := e.appendRecord(ctx, a, capEntry); err != nil {
		a.problem("ledger: %s %s: %v", capEntry.Kind, capEntry.Subject, err)
		return
	}
	if a.sel.model != "" { // a selection that did not load ran nothing and records none
		selEntry, err := selectionEntry(a.sel)
		if err == nil {
			err = e.appendRecord(ctx, a, selEntry)
		}
		if err != nil {
			a.problem("ledger: %s %s: %v", KindModelSelection, SubjectModelSelection, err)
			return
		}
	}
	if limEntry, ok, err := sandboxLimitsEntry(); err != nil || ok { // after the selection
		if err == nil {
			err = e.appendRecord(ctx, a, limEntry)
		}
		if err != nil {
			a.problem("ledger: %s %s: %v", KindSandboxLimits, SubjectSandboxLimits, err)
			return
		}
	}
	entries, err := evidenceEntries(a.setup, a.verdict, a.sel.model, a.decisions, a.conns, a.toolRuns, a.snapshot)
	if err != nil {
		a.problem("evidence: %v", err)
		return
	}
	tree, ok, err := e.finalTree(a)
	if err != nil {
		a.problem("%v", err)
		return
	}
	if ok {
		entries = append(entries, tree)
	}
	for _, entry := range entries {
		if err := e.appendRecord(ctx, a, entry); err != nil {
			a.problem("ledger: %s %s: %v", entry.Kind, entry.Subject, err)
			return
		}
	}
	e.recordObservation(ctx, a)
}
