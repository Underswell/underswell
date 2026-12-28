package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"underswell/internal/sourcedriver"
)

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Engine creates and destroys the sandbox of one attempt. Every port it needs is a
// constructor argument; NewEngine refuses a nil one.
type Engine struct {
	Docker  Docker
	Checker MountChecker
	Image   string
	Log     io.Writer // every removal is logged here with its actor
	Actor   string    // who removes objects, in the log (default "engine")

	throwaways throwawayVolumes       // the throwaway project volumes this Engine created
	newToken   func() (string, error) // a throwaway volume's id and nonce; nil means randomToken

	// ExistenceRetryWait is the wait between two tries of the existence query after a failed create
	// (default ExistenceRetryWait).
	ExistenceRetryWait time.Duration

	PollEvery    time.Duration // how often to look for the tool server (default 200ms)
	ReadyTimeout time.Duration // how long to wait for it (default 30s)

	// StartTreeTimeout bounds the read of a starting tree (default StartTreeTimeout).
	StartTreeTimeout time.Duration

	// sourceRun runs the source container under its limit; a fake replaces it to look at the
	// deadline. Nil means docker.
	sourceRun func(ctx context.Context, args []string) (Result, error)

	// newReadID names a target read and a landing; nil means a random UUID. readTimeout replaces
	// TargetReadTimeout when set, so the deadline can be checked quickly.
	newReadID       func() (string, error)
	readTimeout     time.Duration
	exportTimeout   time.Duration               // a shorter ExportTimeout, for a fake Docker
	exportClock     func() func() time.Duration // starts a stopwatch for an export; nil means the wall clock
	landTimeout     time.Duration               // a shorter limit than LandTimeout, for a fake Docker
	landRemoveAfter time.Duration               // a shorter LandRemoveAfter, for a fake Docker
	leftoverNow     func() time.Time            // the clock of the start-up recovery of land and export leftovers; nil means time.Now

	// reviewTimeout replaces ReviewTimeout when set, so the limit can be checked quickly.
	reviewTimeout time.Duration
}

// NewEngine returns an engine over the given Docker, mount validator and image.
func NewEngine(d Docker, check MountChecker, image string, log io.Writer) (*Engine, error) {
	switch {
	case d == nil:
		return nil, errors.New("sandbox engine: no Docker port")
	case log == nil:
		return nil, errors.New("sandbox engine: no log")
	case image == "":
		return nil, errors.New("sandbox engine: no sandbox image")
	}
	return &Engine{Docker: d, Checker: check, Image: image, Log: log, Actor: "engine",
		PollEvery: 200 * time.Millisecond, ReadyTimeout: 30 * time.Second, StartTreeTimeout: StartTreeTimeout,
		ExistenceRetryWait: ExistenceRetryWait}, nil
}

// Request is what one sandbox needs: the attempt, its source and the base commit's digest. The
// source is either the project checkout on the host (a git repository at its base commit), or,
// under S2, the project volume and its configured target ref, from which the source container
// materializes the base. The two never mix.
type Request struct {
	AttemptID     string
	ProjectDir    string
	ProjectVolume string
	TargetRef     string
	BaseCommit    string
	// Transfer, for a successor phase of a workflow: the predecessor attempt whose transfer volume the
	// worktree is cloned from, at BaseCommit, the accepted final commit. It never mixes with the other
	// sources.
	Transfer, ToolTmp string // ToolTmp: the product's /tmp size (ToolTmpfsFor), set by the engine alone; "" is the installation's
	// Writes is the step's write paths: the engine alone sets them, from the product's step; never the
	// agent, the prompt, the task text or a file in a volume.
	Writes []string
	// Deps are the attempt's dependency mounts (DepMount), set by the engine alone.
	Deps []DepMount
	// Image is the attempt's own sandbox image, composed for its task (an image id), set by the engine alone; "" is the engine's.
	Image string
	// Open makes the sandbox the open mode's: Image is then the project's own.
	Open *Open
	// ReadStartTree, set by the engine alone and only when the compiled step asks: read the starting
	// tree's manifest right after the base commit's check.
	ReadStartTree bool
}

// fromVolume says whether the request selects the S2 project-volume source.
func (r Request) fromVolume() bool { return r.ProjectVolume != "" }

// Sandbox is the attempt environment (data-flow contract, row 6) of one running sandbox.
type Sandbox struct {
	AttemptID   string
	Container   string // name
	ContainerID string
	SockVolume  string
	WorkVolume  string
	ImageID     string // digest of the image the container runs
	ExecUser    string // who the engine's own commands run as; "" is the container's user (875: set in the open mode)
	BaseCommit  string // HEAD of the worktree at start, equal to the request's

	// Under S2 only: the stopped source container, kept until the teardown, and the driver's report
	// with the measured preparation time.
	SourceContainer string
	SourceReport    sourcedriver.Report
	SourceElapsed   time.Duration

	// Under a transfer only: the population container while this start owns it, so that a failed or
	// cancelled start removes it before the volumes, outside its own context ("" once it is removed,
	// checked); and the content digest (revision 1) of the starting tree, measured before the sandbox
	// started, the worktree's root .git left out. The engine binds it to the predecessor's passing
	// verdict before any agent starts.
	PopulationContainer string
	StartDigest         string

	// StartTree is the manifest of the starting tree, read right after the base commit's check when
	// the request asked for it; nil otherwise.
	StartTree *Tree
}

// startPlan is everything one start needs, decided and checked before anything exists.
type startPlan struct {
	spec                   Spec
	req                    Request
	run, prepare, populate []string // the docker arguments of the three containers
	source                 []string // under S2, the source container's, in place of populate
	transfer               []string // under a transfer, the population container's, in place of populate
}

// stepError is a failed step of a start. Its message is the one callers see.
type stepError struct {
	step string
	err  error
}

func stepErrorf(step string, err error) *stepError { return &stepError{step: step, err: err} }

func (s *stepError) Error() string { return fmt.Sprintf("sandbox %s: %v", s.step, s.err) }
func (s *stepError) Unwrap() error { return s.err }

// Start creates the attempt's volumes, gives them their ownership, puts the project at
// its base commit into the worktree, starts the sandbox and waits for its tool server.
// On any failure it destroys what it created.
func (e *Engine) Start(ctx context.Context, req Request) (*Sandbox, error) {
	p, err := e.plan(ctx, req)
	if err != nil {
		return nil, err
	}
	// sb names only what this start established as its own: the names were free when
	// it began, and each is added once its object exists. A failed start removes what
	// sb names and nothing else (AGENTS.md rule 6).
	sb := &Sandbox{AttemptID: p.spec.AttemptID}
	for _, step := range []func(context.Context, startPlan, *Sandbox) error{
		e.createVolumes, e.prepareWorktree, e.runSandbox,
		func(ctx context.Context, p startPlan, sb *Sandbox) error {
			return e.verifyWorktree(ctx, sb, p.req.BaseCommit)
		},
		func(ctx context.Context, p startPlan, sb *Sandbox) error {
			if !p.req.ReadStartTree {
				return nil
			}
			return e.readStartTree(ctx, sb)
		},
	} {
		if err := step(ctx, p, sb); err != nil {
			return nil, e.abandon(ctx, sb, err)
		}
	}
	return sb, nil
}

// plan validates the request and builds the arguments of every container. It creates
// nothing: it refuses a malformed commit or attempt, a project that is not the base
// commit and names that already exist.
func (e *Engine) plan(ctx context.Context, req Request) (startPlan, error) {
	img, ierr := e.imageOf(req)
	if ierr != nil {
		return startPlan{}, ierr
	}
	spec := NewSpec(req.AttemptID, img)
	spec.Writes = req.Writes
	if !commitPattern.MatchString(req.BaseCommit) {
		return startPlan{}, fmt.Errorf("base commit %q is not a 40-character commit digest", req.BaseCommit)
	}
	p := startPlan{spec: spec, req: req}
	var err error
	if req.Open == nil {
		p.run, err = runArgsForDeps(spec, req.ToolTmp, req.Deps, e.Checker)
	} else {
		spec.HelperImage, p.spec.HelperImage = e.Image, e.Image // the helpers stay the release's own
		p.run, err = openRunArgs(spec, req.Open, e.Checker)
	}
	if err != nil {
		return startPlan{}, err
	}
	if p.prepare, err = PrepareArgs(spec, e.Checker); err != nil {
		return startPlan{}, err
	}
	names := []struct{ kind, name string }{
		{"volume", spec.SockVolume}, {"volume", spec.WorkVolume}, {"container", spec.ContainerName()},
	}
	switch {
	case req.Transfer != "":
		name, err := e.planTransfer(&p)
		if err != nil {
			return startPlan{}, err
		}
		names = append(names, struct{ kind, name string }{"container", name})
	case req.fromVolume():
		if req.ProjectDir != "" {
			return startPlan{}, errors.New("a request names both a project directory and a project volume; the sources never mix")
		}
		src := SourceSpec{AttemptID: req.AttemptID, Image: e.Image, ProjectVolume: req.ProjectVolume, TargetRef: req.TargetRef, Base: req.BaseCommit}
		if p.source, err = SourceArgs(src, e.Checker); err != nil {
			return startPlan{}, err
		}
		names = append(names, struct{ kind, name string }{"container", src.ContainerName()})
	default:
		if req.TargetRef != "" {
			return startPlan{}, errors.New("a target ref without a project volume; the host-directory source has none")
		}
		if p.populate, err = PopulateArgs(spec, e.Checker); err != nil {
			return startPlan{}, err
		}
		if err := checkProject(req.ProjectDir, req.BaseCommit); err != nil {
			return startPlan{}, err
		}
	}
	if err := e.requireFreeNames(ctx, names); err != nil {
		return startPlan{}, err
	}
	return p, nil
}

// createVolumes creates the socket and worktree volumes with the attempt's label.
func (e *Engine) createVolumes(ctx context.Context, p startPlan, sb *Sandbox) error {
	if err := e.createVolume(ctx, p.spec, p.spec.SockVolume, &sb.SockVolume); err != nil {
		return err
	}
	return e.createVolume(ctx, p.spec, p.spec.WorkVolume, &sb.WorkVolume)
}

// createVolume creates one volume and records its name in *record once it exists. A
// create that failed but left this start's volume behind records it too, so the
// teardown removes it.
func (e *Engine) createVolume(ctx context.Context, spec Spec, name string, record *string) error {
	if _, err := e.docker(ctx, nil, "volume", "create", "--label="+labelAttempt+"="+spec.AttemptID, name); err != nil {
		found, unanswered := e.createdByThisStart(ctx, "volume", name, spec.AttemptID)
		if found {
			*record = name
		}
		return stepErrorf("volume create", withUnanswered(err, unanswered))
	}
	*record = name
	return nil
}

// prepareWorktree gives the volumes their ownership and puts the project in the worktree:
// the host checkout as a tar or, under S2, the source container.
func (e *Engine) prepareWorktree(ctx context.Context, p startPlan, sb *Sandbox) error {
	if _, err := e.docker(ctx, nil, p.prepare...); err != nil {
		return stepErrorf("prepare", err)
	}
	if p.source != nil {
		return e.runSource(ctx, p, sb)
	}
	if p.transfer != nil {
		return e.populateFromTransfer(ctx, p, sb)
	}
	if _, err := e.docker(ctx, tarDir(p.req.ProjectDir), p.populate...); err != nil {
		return stepErrorf("populate", err)
	}
	return nil
}

// runSandbox starts the sandbox container, waits for its tool server and records the
// digest of the image it runs.
func (e *Engine) runSandbox(ctx context.Context, p startPlan, sb *Sandbox) error {
	started, err := e.docker(ctx, nil, p.run...)
	if err != nil {
		found, unanswered := e.createdByThisStart(ctx, "container", p.spec.ContainerName(), p.spec.AttemptID)
		if found {
			sb.Container = p.spec.ContainerName()
		}
		return stepErrorf("sandbox", withUnanswered(err, unanswered))
	}
	sb.Container = p.spec.ContainerName()
	sb.ContainerID = strings.TrimSpace(started.Stdout)
	if o := p.req.Open; o != nil {
		sb.ExecUser = SandboxUser
		if o.After != nil {
			if err := o.After(ctx, sb.Container); err != nil {
				return stepErrorf("sandbox network", err)
			}
		}
	}
	if err := e.waitForToolServer(ctx, sb.Container); err != nil {
		return stepErrorf("tool server", err)
	}
	image, err := e.docker(ctx, nil, "inspect", "--format", "{{.Image}}", sb.Container)
	if err != nil {
		return stepErrorf("inspect", err)
	}
	sb.ImageID = strings.TrimSpace(image.Stdout)
	return nil
}

// ErrWorktreeDiffers is what a check of the worktree answers when the worktree is not exactly
// the commit: HEAD elsewhere, an edited, staged, deleted, untracked or ignored file, or an
// index entry that hides a change. Any other error of the check is an infrastructure failure.
var ErrWorktreeDiffers = errors.New("the worktree is not exactly the commit")

// differs is an ErrWorktreeDiffers that says how.
type differs string

func (d differs) Error() string      { return string(d) }
func (differs) Is(target error) bool { return target == ErrWorktreeDiffers }

// verifyWorktree checks, inside the sandbox, that the worktree is exactly the base
// commit, and records that commit only once it is.
func (e *Engine) verifyWorktree(ctx context.Context, sb *Sandbox, base string) error {
	if err := e.checkWorktree(ctx, sb, base, "base commit"); err != nil {
		return err
	}
	sb.BaseCommit = base
	return nil
}

// VerifyCommit checks, inside the sandbox, that the worktree is exactly commit: the same check
// Start makes against the base commit (data-flow contract, row 7), made against the final commit
// once the run is over (condition a). It records nothing. A worktree that differs is an error that
// is ErrWorktreeDiffers and names how it differs.
func (e *Engine) VerifyCommit(ctx context.Context, sb *Sandbox, commit string) error {
	if !commitPattern.MatchString(commit) {
		return fmt.Errorf("final commit %q is not a 40-character commit digest", commit)
	}
	return e.checkWorktree(ctx, sb, commit, "final commit")
}

// checkWorktree is the one function that judges a worktree against a commit. what names the
// commit in the messages ("base commit" or "final commit").
func (e *Engine) checkWorktree(ctx context.Context, sb *Sandbox, commit, what string) error {
	head, err := e.Exec(ctx, sb, "git", "rev-parse", "HEAD")
	if err != nil {
		return stepErrorf(what, err)
	}
	if got := strings.TrimSpace(head.Stdout); got != commit {
		return stepErrorf(what, differs(fmt.Sprintf("worktree HEAD is %s, not the %s %s", got, what, commit)))
	}
	// The live index is looked at first. Rebuilding it (below) erases exactly what is forbidden
	// in it: staged content, and the assume-unchanged and skip-worktree flags. Neither question
	// is answered from the stat data the index carries: the flags are read from the entries,
	// and the staged content is the index compared with the commit's tree.
	flags, err := e.Exec(ctx, sb, append([]string{"git"}, flagsArgs...)...)
	if err != nil {
		return stepErrorf("worktree index", err)
	}
	if flagged := flaggedEntries(flags.Stdout); flagged != "" {
		return stepErrorf("worktree index", differs(fmt.Sprintf("index entries hide changes from git status (the %s %s):\n%s", what, commit, flagged)))
	}
	staged, err := e.Exec(ctx, sb, append([]string{"git"}, stagedArgs(commit)...)...)
	if err != nil {
		return stepErrorf("worktree index", err)
	}
	if strings.TrimSpace(staged.Stdout) != "" {
		return stepErrorf("worktree index", differs(fmt.Sprintf("the index holds staged content that is not the %s %s:\n%s", what, commit, strings.TrimRight(staged.Stdout, "\n"))))
	}
	// The index that came with the copy carries stat data git trusts; rebuild it from
	// the commit so the status below reads the bytes of the files.
	if _, err := e.Exec(ctx, sb, append([]string{"git"}, readTreeArgs(commit)...)...); err != nil {
		return stepErrorf("worktree index", err)
	}
	status, err := e.Exec(ctx, sb, append([]string{"git"}, statusArgs...)...)
	if err != nil {
		return stepErrorf("worktree status", err)
	}
	if strings.TrimSpace(status.Stdout) != "" { // the two-letter status column keeps its leading space in the message
		return stepErrorf("worktree status", differs(fmt.Sprintf("the worktree differs from the %s %s:\n%s", what, commit, strings.TrimRight(status.Stdout, "\n"))))
	}
	return nil
}

// stagedArgs list what the index holds that the commit's tree does not (an addition, a
// change or a removal), whatever the files contain: it compares the index with the tree and
// reads no stat data.
func stagedArgs(commit string) []string {
	return []string{"diff-index", "--cached", "--name-status", commit}
}

// abandon destroys what a failed start created, outside the start's own context (which
// may be the very thing that was canceled), and returns the step's error, with the
// teardown's own failure added when there is one.
func (e *Engine) abandon(ctx context.Context, sb *Sandbox, cause error) error {
	cleanup, cancel := detached(ctx)
	defer cancel()
	if derr := e.Destroy(cleanup, sb); derr != nil {
		return fmt.Errorf("%w (and the cleanup failed: %v)", cause, derr)
	}
	return cause
}

// The existence query after a failed create is asked up to ExistenceTries times, ExistenceRetryWait
// apart, inside the one detached two-minute context that already bounded the single query, so a
// failed start takes no longer than before in the worst case. Three tries is the example, accepted
// by the owner; five seconds lets a daemon that refused a connection for a moment (a restart of the
// rootless daemon or its socket) answer, and the two waits (10s) leave most of the two minutes to
// the tries themselves. Only a query that could not be answered is asked again: an answered "no" is
// final.
const (
	ExistenceTries     = 3
	ExistenceRetryWait = 5 * time.Second
)

// AskExistence asks up to ExistenceTries times, wait apart, until one try answers, within ctx.
// It returns the answer, or false and the last try's error when no try answered: an answer that
// cannot be had is "no".
func AskExistence(ctx context.Context, wait time.Duration, ask func(context.Context) (bool, error)) (bool, error) {
	var last error
	for try := 1; try <= ExistenceTries; try++ {
		found, err := ask(ctx)
		if err == nil {
			return found, nil
		}
		last = err
		if try == ExistenceTries {
			break
		}
		pause := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			pause.Stop()
			return false, fmt.Errorf("%w (and %v)", last, ctx.Err())
		case <-pause.C:
		}
	}
	return false, last
}

// ExistenceUnanswered is the limit for one object, as the start's error and the settled reason
// carry it: nothing removes an object whose existence could not be asked.
func ExistenceUnanswered(kind, name string, err error) error {
	return fmt.Errorf("whether this start left %s %s could not be asked in %d tries (%v); if it exists it is not removed and stays until a human removes it", kind, name, ExistenceTries, err)
}

// withUnanswered adds the limit's text to a create step's error when the existence query had no
// answer.
func withUnanswered(err, unanswered error) error {
	if unanswered == nil {
		return err
	}
	return fmt.Errorf("%w; %v", err, unanswered)
}

// detached returns a context that outlives the cancellation of ctx, for the work that
// must still happen after it: finding out what a start created and removing it.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
}

// createdByThisStart reports whether a create call that failed (or was canceled) left
// an object behind that is this start's: its name was free when the start began, and
// it carries the attempt's label. The question is asked outside the start's own
// context, which may be the very thing that was canceled. An answer that cannot be
// had is "no": nothing is removed on a guess.
//
// The query is asked again when it had no answer (AskExistence); when no try answered, the
// second result is the limit's text (ExistenceUnanswered).
func (e *Engine) createdByThisStart(ctx context.Context, kind, name, attemptID string) (bool, error) {
	probe, cancel := detached(ctx)
	defer cancel()
	yes, err := AskExistence(probe, e.ExistenceRetryWait, func(ctx context.Context) (bool, error) {
		found, err := e.existing(ctx, kind, name, "--filter=label="+labelAttempt+"="+attemptID)
		return len(found) > 0, err
	})
	if err != nil {
		return false, ExistenceUnanswered(kind, name, err)
	}
	return yes, nil
}

// requireFreeNames refuses to start over an object that already carries one of the
// attempt's names: it is not this start's, so this start must neither use nor remove it.
func (e *Engine) requireFreeNames(ctx context.Context, names []struct{ kind, name string }) error {
	for _, o := range names {
		found, err := e.existing(ctx, o.kind, o.name)
		if err != nil {
			return fmt.Errorf("looking for an existing %s %s: %w", o.kind, o.name, err)
		}
		if len(found) > 0 {
			return fmt.Errorf("%s %s already exists; it is not this start's and is left alone", o.kind, o.name)
		}
	}
	return nil
}

// existing lists the objects of a kind whose name is exactly name.
// Extra filters narrow it further (for example by label).
func (e *Engine) existing(ctx context.Context, kind, name string, filters ...string) ([]string, error) {
	args := []string{"ps", "--all", "--format", "{{.Names}}", "--filter=name=" + name}
	if kind == "volume" {
		args = []string{"volume", "ls", "--format", "{{.Name}}", "--filter=name=" + name}
	}
	args = append(args, filters...)
	res, err := e.docker(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	var exact []string
	for _, n := range strings.Fields(res.Stdout) {
		if n == name {
			exact = append(exact, n)
		}
	}
	return exact, nil
}

// docker runs one docker command and wraps a failure with the command's stderr.
func (e *Engine) docker(ctx context.Context, stdin io.Reader, args ...string) (Result, error) {
	res, err := e.Docker.Run(ctx, stdin, args...)
	if err != nil {
		return res, fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(res.Stderr))
	}
	return res, nil
}

func (e *Engine) waitForToolServer(ctx context.Context, container string) error {
	deadline := time.Now().Add(e.ReadyTimeout)
	for {
		logs, _ := e.Docker.Run(ctx, nil, "logs", container)
		if strings.Contains(logs.Stdout+logs.Stderr, "listening on") {
			return nil
		}
		running, err := e.Docker.Run(ctx, nil, "inspect", "--format", "{{.State.Running}}", container)
		if err == nil && strings.TrimSpace(running.Stdout) == "false" {
			return fmt.Errorf("the tool server is not running; logs: %s", strings.TrimSpace(logs.Stdout+logs.Stderr))
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the tool server did not listen within %v; logs: %s", e.ReadyTimeout, strings.TrimSpace(logs.Stdout+logs.Stderr))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(e.PollEvery):
		}
	}
}

// Exec runs a command inside the sandbox as its own user (the probe path of the
// end-to-end tests; the tools the agent requests reach the container over MCP in C2).
func (e *Engine) Exec(ctx context.Context, sb *Sandbox, argv ...string) (Result, error) {
	args := []string{"exec"}
	if sb.ExecUser != "" { // the worktree's owner, not the open container's root; its HOME is not readable to it
		args = append(args, "--workdir="+WorkDir, "--user="+sb.ExecUser, "--env=HOME=/tmp") // the open container starts in /project
	}
	return e.Docker.Run(ctx, nil, append(append(args, sb.Container), argv...)...)
}

// Destroy removes the sandbox container and the two volumes the sandbox names, by their
// exact names (an object it does not name is not touched), logging who removes what, then checks that nothing carrying the
// attempt's label is left. It is the one place that removes the attempt's objects.
func (e *Engine) Destroy(ctx context.Context, sb *Sandbox) error {
	for _, rm := range [][]string{
		{"rm", "--force", sb.SourceContainer},
		{"rm", "--force", sb.PopulationContainer},
		{"rm", "--force", sb.Container},
		{"volume", "rm", sb.SockVolume},
		{"volume", "rm", sb.WorkVolume},
	} {
		if rm[len(rm)-1] == "" {
			continue // the sandbox never had this object
		}
		e.Remove(ctx, sb.AttemptID, rm...)
	}
	left, err := e.Leftovers(ctx, sb.AttemptID)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return fmt.Errorf("objects of attempt %s are left after the destroy: %s", sb.AttemptID, strings.Join(left, ", "))
	}
	return nil
}

// Leftovers lists the containers, volumes and networks that carry the attempt's label.
func (e *Engine) Leftovers(ctx context.Context, attemptID string) ([]string, error) {
	filter := "--filter=label=" + labelAttempt + "=" + attemptID
	var left []string
	for _, q := range []struct {
		kind string
		args []string
	}{
		{"container", []string{"ps", "--all", "--quiet", filter}},
		{"volume", []string{"volume", "ls", "--quiet", filter}},
		{"network", []string{"network", "ls", "--quiet", filter}},
	} {
		res, err := e.docker(ctx, nil, q.args...)
		if err != nil {
			return nil, fmt.Errorf("listing leftover %ss: %w", q.kind, err)
		}
		for _, id := range strings.Fields(res.Stdout) {
			left = append(left, q.kind+" "+id)
		}
	}
	return left, nil
}
