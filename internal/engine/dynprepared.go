package engine

import (
	"context"
	"errors"

	"underswell/internal/evidence"
	"underswell/internal/prep"
)

// prepared is the entry of the run's project and key: the one this process or the ledger holds when its volume passes
// the check now, else a fresh preparation. One caller per project and key prepares or checks at a time.
func (d *Dynamic) prepared(ctx context.Context, prepare func(context.Context, prep.Run) (prep.Outcome, error), run prep.Run, python string) (evidence.DependencyPreparation, error) {
	key, err := prep.Key(run.In)
	if err != nil {
		return evidence.DependencyPreparation{}, err
	}
	id := run.Project + "/" + key
	f, err := d.claim(ctx, id)
	if err != nil {
		return evidence.DependencyPreparation{}, err
	}
	defer d.release(f, id)
	rec, ok, err := d.usable(ctx, id, key, run)
	switch {
	case err != nil && ctx.Err() != nil:
		return evidence.DependencyPreparation{}, ctx.Err()
	case err != nil:
		return evidence.DependencyPreparation{}, refuse(run.Diagnostics(prep.Outcome{}, err, python)...)
	case ok:
		return rec, nil
	}
	o, err := prepare(ctx, run)
	switch {
	case err != nil && ctx.Err() != nil:
		return evidence.DependencyPreparation{}, errors.Join(ctx.Err(), err)
	case err != nil:
		return evidence.DependencyPreparation{}, refuse(run.Diagnostics(o, err, python)...)
	}
	rec = o.Record(run)
	d.remember(id, rec)
	return rec, nil
}

func refuse(ds ...prep.Diagnostic) error {
	if len(ds) == 0 {
		return errors.New("engine: a refusal with no diagnostic")
	}
	return &DynRefusal{ds}
}

// entriesOf are the two ledger entries of a task's preparation, the resolution first.
func entriesOf(res evidence.ToolchainResolution, dep evidence.DependencyPreparation) ([]evidence.Entry, error) {
	var out []evidence.Entry
	for _, p := range []struct {
		kind, subject string
		payload       func() ([]byte, error)
	}{{evidence.KindToolchainResolution, evidence.SubjectToolchainResolution, res.Payload},
		{evidence.KindDependencyPreparation, evidence.SubjectDependencyPreparation, dep.Payload}} {
		raw, err := p.payload()
		if err != nil {
			return nil, err
		}
		e, err := evidence.NewEntry(p.kind, p.subject, raw)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}
