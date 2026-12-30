package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// Submission is a task the API asks the engine to store and run: the project's name and source, its
// base commit, the instruction and the account that asks. The source is either the host checkout
// (ProjectDir) or, under S2, the project volume and its configured full target ref; the two never
// mix. ProductInput is the product's input, nil for none: checked by the product before anything is
// stored.
type Submission struct {
	Project, ProjectDir, BaseCommit, Instruction, CreatedBy string
	ProjectVolume, TargetRef                                string
	ProductInput                                            []byte
	// Entry is the Planner sequencer's entry try, nil for any other task.
	Entry *storage.PlanEntry
	// Work is the item of Bosun's list that the task is for, nil for any other task.
	Work *BosunWork
}

// ErrBadInput is a submission whose product input the product refuses: no task and no attempt are
// created.
var ErrBadInput = errors.New("the task's product input is refused")

// TargetReader is the trusted task-start read of an S2 project volume's configured target ref (the
// read-only project mount, Git prefix and suffixes). It returns the ref's commit, or an error for a
// missing, symbolic or malformed ref. That known case wraps ErrTargetNotACommit; any other error
// means the read itself failed, including a base that is not a commit of the project (the
// submission's base, or a decision's expected old commit). SandboxTargets is the real one.
type TargetReader interface {
	ReadTarget(ctx context.Context, volume, ref, base string) (string, error)
}

// ErrTargetNotACommit is a completed read that found the target ref missing, symbolic or naming no
// commit (the reader's codes target-unreadable and symbolic-target): the ref has moved from any
// reviewed commit.
var ErrTargetNotACommit = errors.New("the target ref names no commit")

// ErrStaleTarget is an S2 submission whose configured target ref is not exactly at the submitted
// base commit, or could not be read; no attempt opens.
var ErrStaleTarget = errors.New("the configured target ref is not at the submitted base commit")

// ErrUnexpectedMetadata is a completed target read that the raw metadata validation refused: it is
// its own error, never a stale target. Its MetadataError carries the refused path, which the engine
// logs with the actor and never puts in an API answer.
var ErrUnexpectedMetadata = errors.New("the project repository holds unexpected metadata")

// MetadataError is ErrUnexpectedMetadata with the refused path in a typed field.
type MetadataError struct {
	Path string
}

func (m *MetadataError) Error() string { return ErrUnexpectedMetadata.Error() + ": " + m.Path }

// Is makes every MetadataError an ErrUnexpectedMetadata.
func (m *MetadataError) Is(target error) bool { return target == ErrUnexpectedMetadata }

// logMetadata logs the refused path of a metadata refusal once, with the actor, and says whether
// err is one.
func (e *Engine) logMetadata(err error, at string) bool {
	var me *MetadataError
	if !errors.As(err, &me) {
		return false
	}
	e.logf("engine: %s refused: unexpected metadata %s (actor: engine)", at, me.Path)
	return true
}

// fromVolume says whether the submission selects the S2 project-volume source.
func (s Submission) fromVolume() bool { return s.ProjectVolume != "" || s.TargetRef != "" }

// check refuses an incomplete submission, or one whose source is incomplete or mixed, before
// the engine touches anything.
func (e *Engine) check(s Submission) error {
	switch {
	case s.Project == "" || s.BaseCommit == "" || s.Instruction == "" || s.CreatedBy == "":
		return errors.New("engine: incomplete submission")
	case !s.fromVolume() && s.ProjectDir == "":
		return errors.New("engine: incomplete submission: no source")
	case s.fromVolume() && (s.ProjectVolume == "" || s.TargetRef == ""):
		return errors.New("engine: an S2 source needs both its project volume and its target ref")
	case s.fromVolume() && s.ProjectDir != "":
		return errors.New("engine: a submission names both a project directory and a project volume; the sources never mix")
	case s.fromVolume() && e.cfg.Targets == nil:
		return errors.New("engine: an S2 submission needs the task-start target reader, which is not configured")
	}
	p, err := e.products().Select(s.ProductInput)
	if err != nil {
		return fmt.Errorf("engine: %w: %v", ErrBadInput, err)
	}
	// Select also takes an input only the Gradle variant accepts; a server that resolves no build tool runs p as it is.
	if err := product.CheckInput(p, s.ProductInput); err != nil && e.cfg.Dynamic.route(p) == "" {
		return fmt.Errorf("engine: %w: %v", ErrBadInput, err)
	}
	// Q-IMG (a): a profile's task needs the profile's approved image as the server's image.
	if err := TaskImageRefusal(e.cfg.Dynamic, p, e.cfg.SandboxImage); err != nil {
		return fmt.Errorf("engine: %w: %v", ErrBadInput, err)
	}
	return nil
}

// ImageRefusal says why a server whose sandbox image is image cannot run p's tasks, or nil (Q-IMG (a)): a product
// that names a profile needs the profile's approved image. The create check and the console's task context (console
// v2 S1c) share it.
func ImageRefusal(p product.Product, image string) error {
	if ref, ok := profileImage(p.ImageProfile); p.ImageProfile != "" && (!ok || ref != image) {
		return fmt.Errorf("profile %s needs its approved image as the server's sandbox image", p.ImageProfile)
	}
	return nil
}

// profileImage is the approved image of a profile (internal/sandbox); a check of this package swaps it.
var profileImage = sandbox.ApprovedProfileImage

// readTarget compares the configured target ref with the submitted base under the exclusion
// the engine already holds and Land's exclusion (holdTarget, lanes B), held until the create.
func (e *Engine) readTarget(ctx context.Context, s Submission) error {
	commit, err := e.cfg.Targets.ReadTarget(ctx, s.ProjectVolume, s.TargetRef, s.BaseCommit)
	switch {
	case e.logMetadata(err, "submit of "+s.ProjectVolume):
		return fmt.Errorf("engine: %w", ErrUnexpectedMetadata)
	case err != nil:
		return fmt.Errorf("engine: %w: the target read failed: %v", ErrStaleTarget, err)
	case commit != s.BaseCommit:
		return fmt.Errorf("engine: %w", ErrStaleTarget)
	}
	return nil
}

// newTask is the stored task: under S2 its target is the volume and the full ref, its immutable
// source binding.
func (s Submission) newTask() storage.NewTask {
	t := storage.NewTask{Project: s.Project, BaseCommit: s.BaseCommit, Instruction: s.Instruction, CreatedBy: s.CreatedBy, ProductInput: s.ProductInput}
	if s.fromVolume() {
		t.Target = storage.Target{Repository: s.ProjectVolume, Ref: s.TargetRef}
	}
	return t
}

// Submit stores the task and opens its attempt in one statement through the engine's own store,
// returns both ids, and runs the attempt in the background with the context run, so the request
// that asked may end first. The checks of Run hold: the engine starts (lock, then recovery) before
// anything is written, one attempt at a time is refused with storage.ErrAttemptOpen before the
// store is asked, and Close waits for the background run, teardown and settlement included.
func (e *Engine) Submit(ctx, run context.Context, s Submission) (Submitted, error) {
	if err := e.check(s); err != nil {
		return Submitted{}, err
	}
	if err := e.depsAtCreate(s); err != nil {
		return Submitted{}, err
	}
	if err := e.resolveAtCreate(ctx, s); err != nil {
		return Submitted{}, err
	}
	p, hold, err := e.beginTask(ctx, Task{ProductInput: s.ProductInput})
	if err != nil {
		return Submitted{}, err
	}
	// Both holds are given back at every end, also a panic; the slot passes to the workflow when it starts.
	started := false
	defer func() {
		if !started {
			hold.release()
		}
	}()
	unhold, err := e.holdTarget(s)
	if err != nil {
		return Submitted{}, err
	}
	unhold = sync.OnceFunc(unhold)
	defer unhold()
	if s.fromVolume() {
		if err := e.readTarget(ctx, s); err != nil {
			return Submitted{}, err
		}
	}
	taskID, attemptID, err := e.storeTask(ctx, s, hold.n)
	unhold()
	if err != nil {
		if errors.Is(err, ErrWorkUnknown) {
			e.keepLost(*s.Work, hold)
			started = true
		}
		if errors.Is(err, errAnswerLost) { // nothing runs: the slot is free before the wake
			hold.release()
			started = true
			e.wake()
		}
		return Submitted{}, fmt.Errorf("engine: create task and open attempt: %w", err)
	}
	a := &attempt{id: attemptID, step: 1, task: Task{ID: taskID, ProjectDir: s.ProjectDir, ProjectVolume: s.ProjectVolume, TargetRef: s.TargetRef, BaseCommit: s.BaseCommit, Instruction: s.Instruction, ProductInput: s.ProductInput, Landing: s.fromVolume(), base: s.BaseCommit, slot: hold.n, project: s.Project}, prod: p}
	sub := e.background(run, a, hold)
	started = true
	return sub, nil
}

// products is the set a task's product is selected from: the configured set, or the one configured
// product when none is configured.
func (e *Engine) products() product.Set {
	if len(e.cfg.Products) > 0 {
		return e.cfg.Products
	}
	return product.Set{e.cfg.Product}
}

// productOf is the task's product: the one product of the set that takes its stored input, the same
// in every phase and after a restart, since the input never changes.
func (e *Engine) productOf(t Task) (product.Product, error) {
	p, err := e.products().SelectStored(e.cfg.Stored, t.ProductInput)
	if err != nil {
		return product.Product{}, fmt.Errorf("engine: task %s: %w: %v", t.ID, ErrBadInput, err)
	}
	return e.dynamicProduct(p), nil
}

// storedProduct is the product of a stored task, selected from its stored input: what a read that
// holds only the task's id, as the recovery at start does, uses.
func (e *Engine) storedProduct(ctx context.Context, taskID string) (product.Product, error) {
	input, err := e.cfg.VerdictReads.TaskInput(ctx, taskID)
	if err != nil {
		return product.Product{}, fmt.Errorf("engine: task %s: the input: %w", taskID, err)
	}
	return e.productOf(Task{ID: taskID, ProductInput: input})
}

// beginTask selects the task's product before it enters the engine (begin), so an input that
// no product takes, or that two take, ends the run with no container, no record and no lock.
func (e *Engine) beginTask(ctx context.Context, t Task) (product.Product, *slot, error) {
	p, err := e.productOf(t)
	if err != nil {
		return product.Product{}, nil, err
	}
	s, err := e.begin(ctx)
	return p, s, err
}
