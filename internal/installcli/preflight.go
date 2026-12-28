package installcli

import "context"

// Preflight runs the checks of the machine in their fixed order. A daemon that is not there or
// not rootless ends the list: every later check needs it.
func Preflight(ctx context.Context, env Env) []Finding {
	first := checkRootless(ctx, env)
	found := []Finding{first}
	if !first.OK {
		return found
	}
	for _, check := range []func(context.Context, Env) Finding{checkCompose, checkPort, checkDisk, checkLinger, checkNames} {
		found = append(found, check(ctx, env))
	}
	return found
}
