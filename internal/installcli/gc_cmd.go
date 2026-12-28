package installcli

import "context"

// gcCommand is underswell images gc [--apply] [--volumes]: the recorded release must be whole, then gcRun selects and,
// only with --apply, removes. It needs no account and no database.
func gcCommand(ctx context.Context, std IO, env Env, a trustAsk) error {
	if err := env.Images.Check(); err != nil {
		return err
	}
	return gcRun(ctx, std, env, GCOptions{Apply: a.apply, Volumes: a.volumes})
}
