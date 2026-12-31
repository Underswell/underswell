package runner

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/hostinfo"
	"underswell/internal/vessel/record"
)

// Preflight runs the checks of K11 with the runner stopped, one line each; it never prints the
// token and never pins. Store is opened by the caller (the lock check) and r.Client is set.
func (r *Runner) Preflight(ctx context.Context, freeBytes int64) []Check {
	if runtime.GOOS == "windows" {
		return r.preflightWithWindowsBoundary(ctx, freeBytes, windowsPreflightProbe)
	}
	return r.preflightWithProcessBoundary(ctx, freeBytes, runtime.GOOS == "darwin")
}

// windowsPreflightProbe is the native Windows job boundary probe, set only in Windows builds. A nil
// probe fails the Windows job boundary line closed.
var windowsPreflightProbe func(Config) error

// preflightWithProcessBoundary runs the checks with the process boundary of the platform: on
// Darwin the job account census, which fails when occupied or incomplete; elsewhere the own cgroup.
func (r *Runner) preflightWithProcessBoundary(ctx context.Context, freeBytes int64, darwin bool) []Check {
	return r.preflightChecks(ctx, freeBytes, func(j macJudgment) Check { return r.preflightProcessBoundary(darwin, j) }, false)
}

// preflightWithWindowsBoundary runs the checks with one Windows job boundary line from probe,
// which receives the runner Config once, only after the mount passes. It never reads a cgroup.
func (r *Runner) preflightWithWindowsBoundary(ctx context.Context, freeBytes int64, probe func(Config) error) []Check {
	return r.preflightChecks(ctx, freeBytes, func(macJudgment) Check { return r.preflightWindowsBoundary(probe) }, false)
}

// preflightChecks is the shared check loop; boundary yields the process boundary line and is
// called once, after the mount, config, state and disk lines, but not when the macOS role accounts are
// refused (macJudge; the line then says it was not read). With startup (the macOS startup
// preflight) and passing local checks the hello is retried.
func (r *Runner) preflightChecks(ctx context.Context, freeBytes int64, boundary func(macJudgment) Check, startup bool) []Check {
	var out []Check
	add := func(name string, err error, detail string) {
		if err != nil {
			detail = err.Error()
		}
		out = append(out, Check{name, detail, err == nil})
	}
	add("not root", boolErr(os.Geteuid() != 0, "running as root"), fmt.Sprintf("uid %d", os.Geteuid()))
	if err := r.roleError(); err != nil {
		add("config", err, "")
		return out
	}
	mount := r.preflightMount()
	out = append(out, mount)
	if !mount.OK {
		return out
	}
	add("config", r.Cfg.Check(), r.Cfg.ConnID)
	stateDir := r.Cfg.StateDir()
	add("state writable with fsync and rename", record.WriteAtomic(stateDir, ".preflight", []byte("ok"), 0o600), stateDir)
	os.Remove(stateDir + "/.preflight")
	free, err := hostinfo.AvailableBytes(stateDir)
	if err == nil && free < freeBytes {
		err = fmt.Errorf("%d bytes free, want %d", free, freeBytes)
	}
	add("free disk", err, fmt.Sprintf("%d bytes free", free))
	judged := r.macJudge()
	if judged.refused() {
		// The census looks at the job account by its UID: it is not read while the role accounts are refused.
		out = append(out, Check{"job account quiescent", "not read: the role accounts are refused", false})
	} else {
		out = append(out, boundary(judged))
	}
	if judged.run {
		out = append(out, r.macRoleChecksOf(ctx, judged)...)
	}
	st, ok, err := r.readSlot(ctx)
	add("slot record readable", err, fmt.Sprintf("held %v", ok))
	if err == nil { // a slot that does not read sends nothing
		out = append(out, r.preflightHelloFor(ctx, st, startup && macStartupChecksPass(out))...)
	}
	for _, t := range r.Cfg.ProbeTools() {
		add("tool "+t.Name, boolErr(t.Path != "", "not found on PATH"), t.Path+" "+t.VersionLine)
	}
	return out
}

// On Darwin the census counts the job account that the one judgment j observed, by its UID: no second lookup.
func (r *Runner) preflightProcessBoundary(darwin bool, j macJudgment) Check {
	if darwin {
		pair, err := executor.PairForRole(r.Cfg.Role)
		if err != nil {
			return Check{"job account quiescent", err.Error(), false}
		}
		var empty bool
		if j.run {
			empty = r.jobAccountEmptyOf(j.job)
		} else {
			empty = r.jobAccountEmpty() // no judgment was made: the executor's resolution is the only observation
		}
		if !empty {
			return Check{"job account quiescent", pair.Job + " account census is occupied or incomplete", false}
		}
		return Check{"job account quiescent", pair.Job + " account clear", true}
	}
	path := executor.OwnCgroupProcs()
	if _, err := os.ReadFile(path); err != nil {
		return Check{"own cgroup readable", err.Error(), false}
	}
	return Check{"own cgroup readable", path, true}
}

// preflightWindowsBoundary is the Windows job boundary line: probe must accept the configured
// job identity; a nil probe or any error fails the line. The detail never carries a secret.
func (r *Runner) preflightWindowsBoundary(probe func(Config) error) Check {
	const name = "windows job boundary"
	if probe == nil {
		return Check{name, "no native Windows job boundary probe", false}
	}
	if err := probe(r.Cfg); err != nil {
		return Check{name, err.Error(), false}
	}
	return Check{name, "job token for " + r.Cfg.WindowsJobSID + " and a fresh Job Object", true}
}
