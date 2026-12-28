package installcli

import (
	"fmt"
	"maps"
	"slices"
)

// open runs plan and verify, which change nothing, then opens the journal with their facts and both
// phases done.
func (u *upgradeRun) open() error {
	steps := u.steps()
	for i := 0; i < 2; i++ {
		if err := steps[i](); err != nil {
			return fmt.Errorf("STOP %s: %w; nothing was changed", upgradePhases[i], err)
		}
	}
	u.id = fmt.Sprintf("%s-to-%s-%s", u.from.Version, u.to.Version, u.env.Now().UTC().Format("20060102T150405Z"))
	u.j = &Journal{Kind: "upgrade", ID: u.id, From: u.from.Version, To: u.to.Version}
	if err := OpenJournal(u.env.StateDir, u.j); err != nil {
		return err
	}
	for _, k := range slices.Sorted(maps.Keys(u.facts)) {
		if err := u.fact(k, u.facts[k]); err != nil {
			return err
		}
	}
	for _, phase := range upgradePhases[:2] {
		if err := u.j.Enter(u.env.StateDir, phase); err != nil {
			return err
		}
		if err := u.j.Finish(u.env.StateDir, phase); err != nil {
			return err
		}
	}
	return nil
}

// steps are the steps of an upgrade, one per phase, in the order of upgradePhases.
func (u *upgradeRun) steps() []func() error {
	return []func() error{u.plan, u.verify, u.drainAndStop, u.backUp, u.migrate, u.switchOver, u.start, u.health}
}

// run enters, runs and finishes every phase after the one done, then closes the journal.
func (u *upgradeRun) run() error {
	steps := u.steps()
	u.served = slices.Index(upgradePhases, u.j.Entered) >= slices.Index(upgradePhases, "started")
	u.reapply = slices.Index(upgradePhases, u.j.Entered) >= slices.Index(upgradePhases, "migrated")
	for i, phase := range upgradePhases {
		if i <= slices.Index(upgradePhases, u.j.Done) {
			continue
		}
		if err := u.j.Enter(u.env.StateDir, phase); err != nil {
			return err
		}
		if err := steps[i](); err != nil {
			return u.stop(phase, err)
		}
		if err := u.j.Finish(u.env.StateDir, phase); err != nil {
			return err
		}
	}
	if err := CloseJournal(u.env.StateDir, *u.j); err != nil {
		return err
	}
	u.say("upgraded: %s -> %s (database %d -> %d); the previous release is kept for underswell rollback", u.from.Version, u.to.Version, u.n, schema)
	return nil
}
