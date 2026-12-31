package authcmd

import (
	"context"
	"fmt"
	"time"

	"underswell/internal/storage"
)

// runRunner runs one runner subcommand on the uw_auth store and prints its outcome, never a secret.
func runRunner(ctx context.Context, cmd string, store *storage.AuthStore, std IO, name, runner, id string, digest []byte, ttl time.Duration) error {
	switch cmd {
	case "register-runner":
		rid, err := store.RegisterRunner(ctx, name, "uw-auth")
		if err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, fmt.Sprintf("runner %s registered as %s", name, rid))
	case "register-runner-token":
		expires, err := store.RegisterRunnerToken(ctx, id, runner, digest, ttl)
		if err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, fmt.Sprintf("runner token %s of runner %s registered; it expires at %s", id, runner, expires.UTC().Format(time.RFC3339)))
	case "revoke-runner-token":
		ok, err := store.RevokeRunnerToken(ctx, id)
		if err == nil && !ok {
			std.line.gone(store.RunnerTokenRevoked(ctx, id))
			err = fmt.Errorf("no unrevoked runner token %s", id)
		}
		if err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, fmt.Sprintf("runner token %s revoked", id))
	case "retire-runner":
		ok, err := store.RetireRunner(ctx, runner)
		if err == nil && !ok {
			std.line.gone(store.RunnerRetired(ctx, runner))
			err = fmt.Errorf("no unretired runner %s", runner)
		}
		if err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, fmt.Sprintf("runner %s retired; its tokens are revoked", runner))
	default:
		runners, err := store.Runners(ctx)
		if err != nil {
			return err
		}
		for _, r := range runners {
			fmt.Fprintln(std.Stdout, fmt.Sprintf("%s %s registered %s by %s, retired %t, live tokens %d", r.ID, r.Name, r.CreatedAt.UTC().Format(time.RFC3339), r.RegisteredBy, r.Retired, r.LiveTokens))
		}
	}
	return nil
}
