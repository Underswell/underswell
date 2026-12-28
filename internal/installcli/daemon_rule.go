package installcli

import (
	"context"
	"errors"
)

// requireDaemon is the daemon rule of up for the commands that run no preflight (lane A rev1
// proof, observation N1): before their first docker command the daemon must be the one a unix
// socket names, answer and be rootless. A failure is the preflight's own line and next action.
func requireDaemon(ctx context.Context, env Env) error {
	found := checkRootless(ctx, env)
	if found.OK {
		return nil
	}
	return errors.New(found.Detail + "; next: " + found.Next)
}
