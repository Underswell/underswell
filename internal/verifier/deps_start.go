package verifier

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// startVerifier starts the attempt's verifier container: with the mounts of its recorded preparation, after the check,
// when it recorded one, else as before.
func (vf *Verifier) startVerifier(ctx context.Context, j *judgment, recs []storage.LedgerRecord, image string) (*sandbox.Sandbox, error) {
	if j.record != nil {
		return nil, j.record
	}
	if j.p.Open {
		if vf.cfg.StartOpen == nil {
			return nil, errors.New("this server has no open project, so the open attempt cannot be run again")
		}
		return vf.cfg.StartOpen(ctx, j.v.AttemptID, image)
	}
	rec, ok, err := recordOf(recs)
	if err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return startVerifier(ctx, vf.cfg.Containers, j.v.AttemptID, image, j.p.ToolTmp)
	}
	if vf.cfg.Deps == nil {
		return nil, errors.New("the attempt recorded a dependency preparation and this verifier cannot check or mount it")
	}
	if vf.cfg.Projects == nil {
		return nil, errors.New("the attempt recorded a dependency preparation and this verifier cannot establish its task's project")
	}
	project, err := vf.cfg.Projects.TaskProject(ctx, j.task)
	if err != nil || project == "" {
		return nil, fmt.Errorf("the project of the attempt's task cannot be established (%q): %v", project, err)
	}
	if rec.res.ComposedID != image {
		return nil, fmt.Errorf("the candidate snapshot ran on image %s, not the composed image %s of the attempt's toolchain resolution", image, rec.res.ComposedID)
	}
	return vf.cfg.Deps.StartCheckedFor(ctx, rec.dep, project, j.v.AttemptID, rec.res.ComposedID, j.p.ToolTmp)
}
