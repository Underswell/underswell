package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/prep"
	"underswell/internal/product"
)

// TaskImageRefusal is ImageRefusal for an engine that may be dynamic: a product that the server routes to a toolchain
// ecosystem runs on the image composed for its task, so it needs no approved image as the server's; every other
// product keeps the check of Q-IMG (a), and a server with no Dynamic is as before (pinned mode).
func TaskImageRefusal(d *Dynamic, p product.Product, image string) error {
	if d.route(p) != "" {
		return nil
	}
	return ImageRefusal(p, image)
}

// dynamicProduct is p as this server runs it: a server with a dynamic sandbox runs a product it routes to a toolchain
// ecosystem in its dynamic form, the variant p names (ForDynamic); every other product, and every product of a server
// with no Dynamic, runs as it is. The same condition as loadToolchain's, so a task's tool is the one its attempts'
// preparation was made for.
func (e *Engine) dynamicProduct(p product.Product) product.Product {
	if e.cfg.Dynamic.route(p) == "" {
		return p
	}
	return p.ForDynamic()
}

// resolveAtCreate resolves a submission's project against the policy before anything is stored: a project that cannot
// build is refused by name here, with no container started and no model token spent.
func (e *Engine) resolveAtCreate(ctx context.Context, s Submission) error {
	p, err := e.products().Select(s.ProductInput)
	d, eco := e.cfg.Dynamic, e.cfg.Dynamic.route(p)
	if err != nil || d == nil || eco == "" {
		return nil
	}
	trees := &markedReads{TreeReader: d.Trees}
	pl, err := PlanFor(ctx, d.Policy, trees, TreeSource{Dir: s.ProjectDir, Volume: s.ProjectVolume, Base: s.BaseCommit}, eco)
	if err == nil && eco == "node" {
		err = nodeAtCreate(p, s.ProductInput, pl)
	}
	if err != nil {
		refused := fmt.Errorf("engine: %w: %w", ErrBadInput, refuse(prep.Diagnose(prep.StageResolve, err)))
		if trees.failed {
			return unreadProject{refused}
		}
		return refused
	}
	// The input was checked as the product reads it; the build tool is known only now, and its variant has its own control files.
	if err := product.CheckInput(p.ForBuildTool(pl.Build.Tool), s.ProductInput); err != nil {
		return fmt.Errorf("engine: %w: for a %s build: %w", ErrBadInput, pl.Build.Tool, err)
	}
	if pl.Build.Tool == "maven" {
		if err := markerImplementation(p, s.ProductInput, pl.Tree); err != nil {
			return fmt.Errorf("engine: %w: %w", ErrBadInput, err)
		}
	}
	if err := lockAtCreate(pl); err != nil {
		return err
	}
	return d.trustAtCreate(ctx, pl)
}

// lockAtCreate converts the plan's Python lock as its preparation will, so that a lock that cannot be installed is
// refused before a model runs.
func lockAtCreate(pl DynPlan) error {
	switch pl.Build.Tool {
	case "uv", "poetry", "pdm", "pipenv":
		if _, _, err := prep.PyLockAt(pl.Build.File, pl.Data[pl.Build.File], pl.Base.Version); err != nil {
			return fmt.Errorf("engine: %w: %w", ErrBadInput, refuse(prep.Diagnose(prep.StageResolve, err)))
		}
	}
	return nil
}

// loadToolchain is the attempt's step before its topology: it resolves the project at the attempt's base commit,
// composes the image, prepares (or finds) the dependencies and keeps the result with the attempt; a later phase of a
// workflow takes its predecessor's record instead (phaseToolchain). A refusal ends the attempt as errored before any
// container of it exists.
func (e *Engine) loadToolchain(ctx context.Context, a *attempt) error {
	d, eco := e.cfg.Dynamic, e.cfg.Dynamic.route(a.prod)
	if eco == "" {
		return nil
	}
	if d == nil || a.static {
		return nil
	}
	defer func() { // Every phase observes with the variant of the build tool its toolchain names
		if a.dyn != nil {
			a.prod = a.prod.ForBuildTool(a.dyn.Tool)
		}
	}()
	project := a.task.project
	if project == "" && d.ProjectOf != nil {
		var err error
		if project, err = d.ProjectOf(ctx, a.task.ID); err != nil {
			return fmt.Errorf("the project of task %s: %w", a.task.ID, err)
		}
	}
	if a.step > 1 {
		env, err := e.phaseToolchain(ctx, d, a, eco, project)
		if err != nil {
			return err
		}
		a.dyn = env
		e.logf("toolchain (actor: engine): attempt %s reuses the record of attempt %s: image %s volume %s key %s", a.id, a.from, env.Image, env.Volume, env.Key)
		return nil
	}
	pl, err := PlanFor(ctx, d.Policy, d.Trees, TreeSource{Dir: a.task.ProjectDir, Volume: a.task.ProjectVolume, Base: a.task.BaseCommit}, eco)
	if err != nil {
		return refuse(prep.Diagnose(prep.StageResolve, err))
	}
	env, err := d.Prepare(ctx, a.id, project, pl)
	if err != nil {
		return err
	}
	a.dyn = &env
	e.logf("toolchain (actor: engine): attempt %s image %s volume %s key %s", a.id, env.Image, env.Volume, env.Key)
	return nil
}

// recordToolchain appends the two entries of the attempt's resolution and preparation, once its sandbox runs and
// before the pin.
func (e *Engine) recordToolchain(ctx context.Context, a *attempt) error {
	if a.dyn == nil {
		return nil
	}
	for _, entry := range a.dyn.Entries {
		if err := e.appendRecord(ctx, a, entry); err != nil {
			return err
		}
	}
	return nil
}

// ErrProjectUnread marks a refusal that came from a read of the project that failed: a later try can read it.
var ErrProjectUnread = errors.New("the project could not be read")

type unreadProject struct{ error }

func (u unreadProject) Is(target error) bool { return target == ErrProjectUnread }
func (u unreadProject) Unwrap() error        { return u.error }

// markedReads notes that a read of the project's tree failed.
type markedReads struct {
	TreeReader
	failed bool
}

func (m *markedReads) List(ctx context.Context, src TreeSource) ([]prep.File, error) {
	list, err := m.TreeReader.List(ctx, src)
	m.failed = m.failed || err != nil
	return list, err
}

func (m *markedReads) Read(ctx context.Context, src TreeSource, paths []string) (map[string][]byte, error) {
	data, err := m.TreeReader.Read(ctx, src, paths)
	m.failed = m.failed || err != nil
	return data, err
}
