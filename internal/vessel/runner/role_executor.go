package runner

import (
	"errors"
	"time"

	"underswell/internal/vessel/executor"
)

// The runner asks the executor to end, confirm and observe the job account only through the methods below, so every
// call names the runner's role (the verify runner reaps uwverify, not uwjob), except the census of an account already
// resolved (jobAccountEmptyOf). A check replaces the variables to see what is asked.
var (
	terminateAccount = executor.TerminateFor
	confirmedAccount = executor.ConfirmedFor
	emptyAccount     = executor.EmptyFor
)

// roleError refuses a runner whose Role is neither empty nor verify. Every entry point of the Runner (Run, Preflight,
// Resolve and ServerLost) asks it first, so a Runner built without the configuration check runs no command (no
// mount check, no census, no reap) before the role is known to be valid.
func (r *Runner) roleError() error {
	if _, err := executor.PairForRole(r.Cfg.Role); err != nil {
		return errors.New("runner: Role must be empty or verify")
	}
	return nil
}

// terminateJobAccount reaps the job account of the role, waiting the configured grace.
func (r *Runner) terminateJobAccount() bool {
	return terminateAccount(r.Cfg.Role, 0, time.Duration(r.Cfg.GraceSeconds)*time.Second, r.CgroupProcs)
}

// jobAccountConfirmed observes whether the termination of the role's job account is confirmed.
func (r *Runner) jobAccountConfirmed() bool { return confirmedAccount(r.Cfg.Role, r.CgroupProcs) }

// jobAccountEmpty observes whether the role's job account has no process (the executor resolves it by the role).
func (r *Runner) jobAccountEmpty() bool { return emptyAccount(r.Cfg.Role, r.CgroupProcs) }

// emptyAccountOf is the macOS census of the account with this UID (no account lookup). A check replaces it.
var emptyAccountOf = func(uid uint32) bool {
	quiet, count, err := executor.Job{}.SystemAccountQuiescent(uid)
	return accountCensusEmpty(quiet, count, err)
}

// accountCensusEmpty is true only for a complete census that found no process: no error, a zero count, a quiet answer.
func accountCensusEmpty(quiet bool, count int, err error) bool {
	return err == nil && count == 0 && quiet
}

// jobAccountEmptyOf observes whether the job account with this UID has no process.
func (r *Runner) jobAccountEmptyOf(uid uint32) bool { return emptyAccountOf(uid) }
