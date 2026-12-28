package engine

import (
	"context"

	"underswell/internal/prep"
)

// phaseToolchain is the environment of a later phase: the one its predecessor recorded in its ledger, which it loads, checks
// and runs on as it is. It never plans again and never reads the project volume (the first phase read it; the later
// phases' source comes from the predecessor's transfer). The two entries it recorded are recorded again, byte for byte,
// with this phase, so the phase's evidence names the same resolution and preparation by their digests.
func (e *Engine) phaseToolchain(ctx context.Context, d *Dynamic, a *attempt, eco, project string) (*DynEnv, error) {
	res, dep, entries, err := e.phaseRecord(ctx, a)
	if err != nil {
		return nil, err
	}
	if res.Ecosystem != eco || dep.Ecosystem != eco || res.BuildTool != dep.BuildTool || res.BuildToolVersion != dep.BuildToolVersion {
		return nil, phaseRefusal("the record of attempt %s (%s %s %s, preparation %s %s %s) is not the %s toolchain of this task",
			a.from, res.Ecosystem, res.BuildTool, res.BuildToolVersion, dep.Ecosystem, dep.BuildTool, dep.BuildToolVersion, eco)
	}
	if d.Go {
		if err := RecordRefusal(dep); err != nil {
			return nil, phaseRefusal("the record of attempt %s: %v", a.from, err)
		}
	}
	check := d.recheck
	if check == nil {
		check = d.verifyVolume
	}
	cctx, cancel := context.WithTimeout(ctx, checkBound)
	defer cancel()
	if !prep.IsGeneration(project, dep.Key, dep.Volume) {
		return nil, phaseRefusal("the volume %s of the record of attempt %s is not a generation of the cache volume of project %q and key %.12s", dep.Volume, a.from, project, dep.Key)
	}
	if err := check(cctx, dep, prep.Run{Project: project, Image: res.ComposedID}); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, phaseRefusal("the dependency volume of the record of attempt %s: %v", a.from, err)
	}
	env := &DynEnv{Image: res.ComposedID, Volume: dep.Volume, Key: dep.Key, Ecosystem: dep.Ecosystem, Tool: dep.BuildTool,
		Entries: entries, Notices: res.Notices}
	if dep.BuildTool == "maven" || dep.BuildTool == "gradle" {
		env.ToolDir = dep.BuildTool + "/" + dep.BuildToolVersion
	}
	return env, nil
}
