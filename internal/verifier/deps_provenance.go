package verifier

import (
	"context"
	"fmt"

	"underswell/internal/product"
	"underswell/internal/storage"
)

// recordProvenance is the check of an attempt's toolchain record against its task, made before any container (and the
// third review): the record must be for the ecosystem of the attempt's product; every earlier phase of the task must
// have recorded the very same two entries (their digests), since a later phase runs only on the toolchain its
// predecessor recorded; and an attempt that recorded none must not belong to a task whose earlier phases did, nor an
// attempt that recorded one to a task whose earlier phase recorded none (a static task stays static). prepared says
// whether the attempt recorded a toolchain; p is its product before any dynamic form.
func (vf *Verifier) recordProvenance(ctx context.Context, a storage.SettledAttempt, p product.Product, rec toolchainRecord, prepared bool) error {
	eco := product.DynEcosystem(p.ImageProfile)
	if node := product.EcosystemOf(p); node == "node" {
		eco = node // the node route is not behind the flag
	}
	if rc, ok := vf.cfg.Deps.(RouteChecker); ok && rc.GoRoute() {
		eco = product.EcosystemOf(p)
		if prepared {
			if err := rc.Guard(rec.dep); err != nil {
				return err
			}
		}
	}
	if prepared && (eco == "" || rec.res.Ecosystem != eco) {
		return fmt.Errorf("the attempt's toolchain record is for the %s ecosystem and its product (profile %s) takes %s", rec.res.Ecosystem, p.ImageProfile, eco)
	}
	if eco == "" || a.Ordinal < 2 {
		return nil
	}
	phases, err := vf.cfg.Settled.Phases(ctx, a.TaskID)
	if err != nil {
		return fmt.Errorf("read the phases of task %s: %w", a.TaskID, err)
	}
	for _, ph := range phases {
		if ph.Ordinal >= a.Ordinal {
			continue
		}
		recs, err := vf.cfg.Settled.Ledger(ctx, ph.AttemptID)
		if err != nil {
			return fmt.Errorf("read the evidence of attempt %s: %w", ph.AttemptID, err)
		}
		earlier, had, err := recordOf(recs)
		switch {
		case err != nil:
			return err
		case had && !prepared:
			return fmt.Errorf("attempt %s of the same task recorded a toolchain and this attempt recorded none", ph.AttemptID)
		case !had && prepared:
			return fmt.Errorf("attempt %s of the same task recorded no toolchain and this attempt recorded one", ph.AttemptID)
		case had && (earlier.resSum != rec.resSum || earlier.depSum != rec.depSum):
			return fmt.Errorf("the toolchain record of this attempt is not the one attempt %s of the same task recorded", ph.AttemptID)
		}
	}
	return nil
}
