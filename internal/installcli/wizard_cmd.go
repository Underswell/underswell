package installcli

import (
	"context"
	"fmt"
	"time"
)

// codeLife is how long a setup code is valid.
const codeLife = time.Hour

// wizardCommand runs the web setup wizard until a project is registered. It reads nothing from stdin. The setup
// code goes to the link line on stdout only: the server gets its hash.
func wizardCommand(ctx context.Context, std IO, env Env) error {
	if err := wizardAllowed(ctx, env); err != nil {
		return err
	}
	count, err := accounts(ctx, env)
	if err != nil {
		return err
	}
	if err := noTasks(ctx, env); err != nil {
		return err
	}
	code, hash, expires := "", "", time.Time{}
	if count == 0 {
		if code, hash, expires, err = newPageCode(env); err != nil {
			return err
		}
	}
	if err := startWizard(ctx, env, hash, expires, ""); err != nil {
		return err
	}
	if err := wizardReady(ctx, std, env); err != nil {
		return err
	}
	link := "wizard: open " + env.Images.wizardURL()
	if code == "" {
		fmt.Fprintln(std.Stdout, link+" (the first account exists: sign in)")
	} else {
		fmt.Fprintln(std.Stdout, link+"#code="+code+" (single use, valid until "+expires.Format(time.RFC3339)+")")
	}
	return waitAndApply(ctx, std, env)
}
