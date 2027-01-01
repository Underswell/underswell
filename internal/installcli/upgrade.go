package installcli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

// upgrade is underswell upgrade VERSION, and underswell upgrade alone, which resumes the open one or else goes to the
// newest published release. The release's own command runs it, holding the lock: plan and verify change nothing; the
// journal opens only after them, and every later phase is entered, run and finished in order. A resumed run enters
// again the phase it had entered: every step can be made again, and the facts on the machine win over the journal.
func upgrade(ctx context.Context, std IO, env Env, c Command) error {
	j, open, err := LoadJournal(env.StateDir)
	if err != nil {
		return err
	}
	target := c.Value
	switch {
	case open && j.Kind != "upgrade":
		return errors.New(j.openLine() + ": underswell rollback resumes it")
	case open && target != "" && target != j.To:
		return errors.New(j.openLine() + ": underswell upgrade resumes it")
	case open:
		target = j.To
	}
	if !open {
		_, registered, err := LoadRegistration(env.StateDir)
		if err != nil {
			return err
		}
		if !registered {
			if some, err := hasOpenImages(ctx, env); err != nil {
				return err
			} else if !some {
				return errors.New(projectlessRefusal)
			}
		}
	}
	if target == "" { // no version and nothing open: the newest published release, fetched first (design B1)
		if target, err = fetchNewest(ctx, std, env); err != nil || target == "" {
			return err
		}
	}
	if handed, err := handToRelease(env, target, []string{"upgrade", target}); handed || err != nil {
		return err
	}
	if err := readyConsole(env, target); err != nil {
		if open {
			return err
		}
		return fmt.Errorf("%w; nothing was changed", err)
	}
	unlock, err := holdLock(env.StateDir)
	if err != nil {
		return err
	}
	defer unlock()
	// Both are read again under the lock, before the way is chosen.
	if j, open, err = LoadJournal(env.StateDir); err != nil {
		return err
	}
	if open && (j.Kind != "upgrade" || j.To != target) {
		return errors.New(j.openLine() + ": nothing was changed")
	}
	_, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	if !open && !registered {
		if some, err := hasOpenImages(ctx, env); err != nil {
			return err
		} else if !some {
			return errors.New(projectlessLate(target))
		}
		return upgradeProjectless(ctx, std, env, target)
	}
	from := j.From
	if !open {
		// Said before the first write: currentVersion moves a command installed by hand.
		p, _, err := installedRelease(ctx, env)
		if err != nil {
			return err
		}
		(&upgradeRun{std: std}).sayWayBack(p, false)
		if from, err = currentVersion(ctx, env); err != nil {
			return err
		}
	}
	u, err := newUpgradeRun(ctx, std, env, from)
	if err != nil {
		return err
	}
	if open {
		u.j, u.id = &j, j.ID
		u.n, _ = strconv.Atoi(j.Facts["from-schema"])
		u.say("resume: %s", j.openLine())
		p, err := readPlaced(releaseDir(env, target))
		if err != nil {
			return err
		}
		if u.to, err = p.side(); err != nil {
			return err
		}
		if err := u.takeUp(); err != nil {
			return fmt.Errorf("STOP resume: %w; the upgrade stays open", err)
		}
	} else if err := u.open(); err != nil {
		return err
	}
	return u.run()
}
