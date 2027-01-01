package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"underswell/internal/codexrun"
	"underswell/internal/evidence"
	"underswell/internal/models"
	"underswell/internal/product"
	"underswell/internal/storage"
)

// Every attempt runs with the selection its open wrote, picked from the revision its task binds; an
// attempt of a task that binds none runs on the unit's model, recorded as revision unit-flag.

// AttemptStarts opens an attempt on a stored task and reads what an attempt opened with.
// storage.EngineStore is the real one.
type AttemptStarts interface {
	// StartAttemptOn opens it on an execution slot (lanes B; 0 is slot 1) with its key's entry of the
	// revision its task binds.
	StartAttemptOn(ctx context.Context, taskID, engineInstance string, k storage.AssignmentKey, slot int) (string, error)
	// AttemptSelection reads what an attempt opened with and the revision its task binds.
	AttemptSelection(ctx context.Context, attemptID string) (storage.Selection, error)
}

// unitFlag is the revision name of an attempt opened with no selection.
const unitFlag = "unit-flag"

// selection is what one attempt runs with; the zero value is a selection that did not load. A load
// that failed after the read keeps the opened row's model in opened, and only there (A4c).
type selection struct {
	key                              storage.AssignmentKey
	runtime, model, effort, revision string
	digest                           string        // the bound revision's digest; "" for the unit flag
	opened                           string        // the opened row's model when its load failed
	rt                               RuntimeImages // the configured runtime it runs on
}

// keyOf is the assignment key of the product's step, from 1. A product without a Key, or a step
// without a role, has none: the open fails closed (A4-D3 (a)).
func keyOf(p product.Product, step int) (storage.AssignmentKey, error) {
	if step < 1 || step > len(p.Workflow) || p.Key == "" || p.Workflow[step-1].Role == "" {
		return storage.AssignmentKey{}, fmt.Errorf("engine: product %q has no assignment key for step %d", p.Name, step)
	}
	return storage.AssignmentKey{Product: p.Key, Role: p.Workflow[step-1].Role}, nil
}

// runtimeName is the primary runtime as the assignment entries name it.
func (e *Engine) runtimeName() string {
	return e.cfg.Runtime.Name()
}

// primary is the primary runtime with the unit's images: an attempt of an unbound task runs on it.
func (e *Engine) primary() RuntimeImages {
	return runtimesOf(e.cfg)[0]
}

// runtimeOn is the runtime an attempt runs on: its selection's, or the primary when it did not load.
func (e *Engine) runtimeOn(a *attempt) RuntimeImages {
	if a.sel.rt.Runtime == nil {
		return e.primary()
	}
	return a.sel.rt
}

// legacySelection is the unit flag's selection, the one read of Config.Model on the attempt path: the
// runtime's default effort on Codex, none on Claude.
func (e *Engine) legacySelection(k storage.AssignmentKey) selection {
	s := selection{key: k, runtime: e.runtimeName(), model: e.cfg.Model, revision: unitFlag}
	s.effort = UnitEffort(s.runtime, s.model)
	return s
}

// UnitEffort is the effort of a run with no stored entry: Codex's is asked for, the other runtimes
// pass none and the CLI takes its own.
func UnitEffort(runtime, model string) string {
	if runtime == "codex" {
		return codexrun.DefaultEffort(model)
	}
	return ""
}

// firstTask is the submission's task with the key and the execution slot of its first attempt.
func (e *Engine) firstTask(s Submission, slot int) (storage.NewTask, error) {
	p, err := e.productOf(Task{ProductInput: s.ProductInput})
	if err != nil {
		return storage.NewTask{}, err
	}
	nt := s.newTask()
	nt.Slot = slot
	nt.First, err = keyOf(p, 1)
	return nt, err
}

// openAttempt opens the attempt of the product's step on a stored task, with the step's key, on
// execution slot slot.
func (e *Engine) openAttempt(ctx context.Context, taskID string, slot int, p product.Product, step int) (string, error) {
	k, err := keyOf(p, step)
	if err != nil {
		return "", err
	}
	return e.cfg.Store.StartAttemptOn(ctx, taskID, e.cfg.Instance, k, slot)
}

// loadSelection reads what the attempt opened with: the first step of execute, so a selection that
// cannot run errors the attempt before any container. An entry must name a runtime of this release
// (A4c: the primary or the extra one), a model its catalog takes and an effort of its runtime's list
// (models.ValidateEntry); a Codex entry with no effort keeps its own text. An unbound task runs on
// the primary.
func (e *Engine) loadSelection(ctx context.Context, a *attempt) error {
	k, _ := keyOf(a.prod, a.step)
	got, err := e.cfg.Store.AttemptSelection(ctx, a.id)
	switch {
	case err != nil:
		return err
	case got.Model == "" && !got.Bound:
		a.sel = e.legacySelection(k)
		a.sel.rt = e.primary()
		return nil
	case got.Model == "":
		return fmt.Errorf("the task binds revision %d and its attempt opened with no selection", got.RevisionID)
	case !got.Bound:
		return errors.New("the attempt opened with a selection and its task binds no revision")
	}
	a.sel.opened = got.Model
	rt, ok := runtimeOf(runtimesOf(e.cfg), got.Runtime)
	switch {
	case !ok:
		return fmt.Errorf("the entry's runtime %q is not a runtime of this release", got.Runtime)
	case got.Runtime == "codex" && got.Effort == "":
		return errors.New("the codex entry has no effort: it is never given the model's default")
	}
	if err := models.ValidateEntry(models.Entry{Runtime: got.Runtime, Product: k.Product, Role: k.Role, Model: got.Model, Effort: got.Effort}); err != nil {
		return err
	}
	if err := rt.Runtime.ValidateModel(got.Model); err != nil {
		return err
	}
	a.sel = selection{key: k, runtime: got.Runtime, model: got.Model, effort: got.Effort, revision: strconv.FormatInt(got.RevisionID, 10), digest: got.RevisionDigest, rt: rt}
	return nil
}

// settledModel is the model an attempt is settled with when its run reported none: its selection's;
// when the selection did not load, the opened row's model (A4c: never another runtime's unit model),
// else the unit's (the run never launched; 001 needs a model).
func (e *Engine) settledModel(s selection) string {
	switch {
	case s.model != "":
		return s.model
	case s.opened != "":
		return s.opened
	}
	return e.legacySelection(s.key).model
}

// orphanModel is the model an orphan is settled with: its own selection's, or the unit's when it
// opened with none or its selection cannot be read.
func (e *Engine) orphanModel(ctx context.Context, id string) string {
	got, err := e.cfg.Store.AttemptSelection(ctx, id)
	if err != nil {
		got = storage.Selection{}
	}
	return e.settledModel(selection{model: got.Model})
}

// checkReported fails an attempt whose run reported another model than its selection's (before
// Settle); the settled model stays the reported one, what ran.
func (e *Engine) checkReported(a *attempt) {
	if a.otherAnswered() {
		a.fail("the run reported model %s; its selection is %s", a.verdict.Model, a.sel.model)
	}
}

// otherAnswered says whether the run reported a model that is not the asked one (models.Answers).
func (a *attempt) otherAnswered() bool {
	return a.verdict.Model != "" && a.sel.model != "" && !models.Answers(a.sel.runtime, a.sel.model, a.verdict.Model)
}

// selectionEntry is the attempt's model-selection evidence: what it ran with, the revision by id or
// unit-flag, and the bound revision's digest.
func selectionEntry(s selection) (evidence.Entry, error) {
	raw, err := json.Marshal(map[string]string{"runtime": s.runtime, "product": s.key.Product, "role": s.key.Role,
		"model": s.model, "effort": s.effort, "revision": s.revision, "digest": s.digest})
	if err != nil {
		return evidence.Entry{}, err
	}
	return evidence.NewEntry(KindModelSelection, SubjectModelSelection, raw)
}
