package runner

import "runtime"

// macPreflight reports whether the macOS lines run: on macOS, and wherever the configuration holds a
// host record (so a check can run them elsewhere with a MacHost).
func (r *Runner) macPreflight() bool { return runtime.GOOS == "darwin" || r.Cfg.hostRecordSet() }

// macJudgment is the ONE observation of the role accounts that a preflight makes: whether the macOS lines run, the
// accounts line, and the job account's UID and whether it resolved. The census decision, the census itself (it counts the
// job account by this UID), the accounts line and the override comparison all use this value, so a lookup that answers
// differently a second time cannot split them.
type macJudgment struct {
	run      bool
	accounts Check
	job      uint32
	resolved bool
}

// macJudge makes the one observation (a single lookup of each account); it observes nothing when the macOS lines do not run.
func (r *Runner) macJudge() macJudgment {
	if !r.macPreflight() {
		return macJudgment{}
	}
	check, job, resolved := r.roleAccounts()
	return macJudgment{true, check, job, resolved}
}

// refused reports whether the macOS lines run and the accounts line fails.
func (j macJudgment) refused() bool { return j.run && !j.accounts.OK }
