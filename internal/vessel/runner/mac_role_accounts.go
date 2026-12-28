package runner

import "underswell/internal/vessel/executor"

// roleAccounts is the accounts line of the preflight and of the gate in front of every entry point: both accounts of the
// role resolve (a lookup that fails is a failure with its cause, never an absent account), neither is root, they differ, the
// service account is the real and the effective UID of this process, and no installed account of the other role has the UID
// of either (every one that does is named; an indeterminate lookup of one is named too and refuses). It also answers the job
// account's UID and whether it resolved.
func (r *Runner) roleAccounts() (check Check, job uint32, okJ bool) {
	h, a := r.Host, r.Cfg
	pair, err := executor.PairForRole(a.Role)
	if err != nil {
		return Check{"role accounts", err.Error(), false}, 0, false
	}
	service, foundS, errS := h.account(pair.Service)
	job, foundJ, errJ := h.account(pair.Job)
	okS, okJ := foundS && errS == nil, foundJ && errJ == nil
	var own []uint32
	if okS {
		own = append(own, service)
	}
	if okJ {
		own = append(own, job)
	}
	problems := h.sharedAccounts(a.Role, own)
	accounts := okS && okJ && service != 0 && job != 0 && service != job && int(service) == h.euid() && int(service) == h.uid() && len(problems) == 0
	detail := accountText(pair.Service, service, foundS, errS) + ", " + accountText(pair.Job, job, foundJ, errJ)
	for _, p := range problems {
		detail += ", " + p
	}
	return Check{"role accounts", detail, accounts}, job, okJ
}
