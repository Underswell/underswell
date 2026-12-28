package executor

import "fmt"

// RoleVerify is the runner role that serves the verify account pair. The empty role is the general pair.
const RoleVerify = "verify"

// AccountPair is the service account of one runner role and the job account it runs steps as.
type AccountPair struct{ Service, Job string }

// PairForRole selects the pair by role: the general runner (empty role) is uwvessel with uwjob and the
// verify runner is uwverifier with uwverify. Any other role is refused.
func PairForRole(role string) (AccountPair, error) {
	switch role {
	case "":
		return AccountPair{Service: "uwvessel", Job: "uwjob"}, nil
	case RoleVerify:
		return AccountPair{Service: "uwverifier", Job: "uwverify"}, nil
	}
	return AccountPair{}, fmt.Errorf("executor: unknown runner role %q", role)
}

// resolvePair validates the actual accounts of a role. Both must be installed with a nonzero UID, the
// calling process must run as the role's service account (real and effective UID), and the job account
// must be another UID. A service that runs as any other account is refused.
func resolvePair(role string, lookup func(name string) (uint32, bool), uid, euid int) (service, job uint32, err error) {
	pair, err := PairForRole(role)
	if err != nil {
		return 0, 0, err
	}
	service, ok := lookup(pair.Service)
	if !ok || service == 0 {
		return 0, 0, fmt.Errorf("executor: service account %s is not installed", pair.Service)
	}
	if int(service) != uid || int(service) != euid {
		return 0, 0, fmt.Errorf("executor: this process (uid %d, euid %d) is not the %s service of role %q (uid %d)",
			uid, euid, pair.Service, role, service)
	}
	job, ok = lookup(pair.Job)
	if !ok || job == 0 {
		return 0, 0, fmt.Errorf("executor: job account %s is not installed", pair.Job)
	}
	if job == service {
		return 0, 0, fmt.Errorf("executor: job account %s has the service's UID", pair.Job)
	}
	return service, job, nil
}
