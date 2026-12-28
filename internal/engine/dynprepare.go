package engine

import (
	"context"
	"errors"
	"slices"

	"underswell/internal/evidence"
	"underswell/internal/prep"
	"underswell/internal/toolimage"
)

// Prepare composes plan's image, makes its build tool present, prepares its dependencies (or finds them already
// prepared for the same key) and builds the two ledger entries of the dynamic path. Every failure is a *DynRefusal
// naming its stage's diagnostics; nothing here runs a model.
func (d *Dynamic) Prepare(ctx context.Context, runID, project string, pl DynPlan) (DynEnv, error) {
	trust, err := d.trustAtStart(ctx, pl)
	if err != nil {
		return DynEnv{}, err
	}
	compose, prepare := d.compose, d.prepare
	if compose == nil {
		compose = func(ctx context.Context, q toolimage.Request) (toolimage.Composed, error) {
			return toolimage.Compose(ctx, d.Docker, q)
		}
	}
	if prepare == nil {
		prepare = func(ctx context.Context, r prep.Run) (prep.Outcome, error) { return prep.Prepare(ctx, d.Docker, r) }
	}
	// The recipe, and with it the lock of a Go project, is read before any container is composed or any tool fetched.
	var excluded []string
	var revision int64
	if d.Excluded != nil {
		if revision, excluded, err = d.Excluded.Excluded(ctx, project); err != nil {
			return DynEnv{}, err
		}
	}
	rec, _, err := recipeOf(pl, excluded)
	if err != nil {
		return DynEnv{}, refuse(prep.Diagnose(prep.StagePrepare, err))
	}
	q := toolimage.Request{Base: pl.Base, Runtimes: pl.Runtimes, CoreID: d.CoreID, Denied: d.Policy.Denied, Declared: pl.Declared}
	c, err := compose(ctx, q)
	if err != nil {
		return DynEnv{}, refuse(prep.Diagnose(prep.StageCompose, err))
	}
	if pl.Ecosystem == "rust" {
		if err := PatchRefusal(pl.Declared, c.Probe["obtained"]); err != nil {
			return DynEnv{}, refuse(prep.Diagnose(prep.StageCompose, err))
		}
	}
	var sum string
	if pl.Dist != nil {
		if sum, err = d.Tools.Ensure(ctx, *pl.Dist, pl.ToolSum); err != nil {
			return DynEnv{}, refuse(prep.Diagnose(prep.StageTools, err))
		}
	}
	run := prep.Run{ID: runID, Project: project, Instance: d.Instance, Image: c.ComposedID, ProxyImage: d.ProxyImage, ToolSHA256: sum, Recipe: rec, Data: pl.Data,
		Excluded: excluded, Limits: d.Limits, Timeout: d.Timeout,
		In: prep.KeyInput{Ecosystem: pl.Ecosystem, Tool: pl.Build.Tool, ToolVersion: pl.Tool.Version, Recipe: rec.Version,
			ComposedID: c.Composition, SourcesRevision: exclusionRevision(excluded), Files: pl.Files}}
	for _, n := range pl.Notices {
		run.Notices = append(run.Notices, n.String())
	}
	run.Notices = append(run.Notices, rec.Notes...)
	run.LeftOut = pl.LeftOut
	for _, l := range pl.LeftOut {
		run.Notices = append(run.Notices, "not given to Gradle: "+l)
	}
	python := ""
	if pl.Ecosystem == "python" {
		python = pl.Base.Version
	}
	dep, err := d.prepared(ctx, prepare, run, python)
	if err != nil {
		return DynEnv{}, err
	}
	dep.SourcesRevision = exclusionsRecorded(revision)
	res := c.Resolution(q, evidence.ToolchainResolution{BuildTool: pl.Build.Tool, BuildToolVersion: pl.Tool.Version,
		PolicyRevision: d.Policy.Revision, Requested: pl.Requested, Notices: run.Notices, Pinned: d.Policy.Pinned})
	res.Trust, res.TrustHost = trust.Level, trust.Host
	env := DynEnv{Image: c.ComposedID, Volume: dep.Volume, Key: dep.Key, Ecosystem: pl.Ecosystem, Tool: pl.Build.Tool, Notices: run.Notices}
	if pl.Dist != nil {
		env.ToolDir = prep.ToolSubpath(*pl.Dist)
	}
	if !slices.Equal(prep.DepMounts(env.Ecosystem, env.Tool, env.ToolDir, env.Volume), prep.DepMountsOf(dep)) {
		return DynEnv{}, refuse(prep.Diagnose(prep.StagePrepare, errors.New("engine: the mounts the sandbox takes are not those of the recorded preparation, which the volume check read")))
	}
	if env.Entries, err = entriesOf(res, dep); err != nil {
		return DynEnv{}, err
	}
	return env, nil
}
