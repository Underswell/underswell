package runner

import (
	"context"

	"underswell/internal/vessel/executor"
)

// macRoleChecks are the lines of a fresh judgment of the accounts (a caller with no judgment yet).
func (r *Runner) macRoleChecks(ctx context.Context) []Check {
	check, job, resolved := r.roleAccounts()
	return r.macRoleChecksOf(ctx, macJudgment{true, check, job, resolved})
}

// macRoleChecksOf are the lines of the verify runner's and the general runner's macOS preflight for the judgment j: the role's
// accounts (none sharing a UID with the other role's), the host record, the launchd override digest, authenticated root, the DNS control name and
// the power settings. The clock line is the hello's skew check; the credential margin follows it.
func (r *Runner) macRoleChecksOf(ctx context.Context, j macJudgment) []Check {
	h, a := r.Host, r.Cfg
	out := []Check{j.accounts}
	if _, err := executor.PairForRole(a.Role); err != nil {
		return out
	}
	record := a.hostRecordSet() && a.checkHostRecord() == nil
	out = append(out, Check{"host record", a.JobDomain, record})
	if record {
		out = append(out, r.overrideCheck(h, j.job, j.resolved))
	}
	root, err := h.command("/usr/bin/csrutil", "authenticated-root", "status")
	out = append(out, Check{"authenticated root", "csrutil authenticated-root status", err == nil && authenticatedRootEnabled(root)})
	// The name is asked as an absolute name (a final dot), so the resolver tries that name only and applies no search suffix.
	addrs, err := h.lookup(ctx, a.DNSControlName+".")
	out = append(out, Check{"DNS control name", a.DNSControlName, err == nil && publicAddresses(addrs)})
	power, err := h.command("/usr/bin/pmset", "-g")
	sleep, restart, ok := powerValues(power)
	return append(out, Check{"power", "sleep " + sleep + ", autorestart " + restart, err == nil && ok && sleep == "0" && restart == "1"})
}
