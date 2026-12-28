package installcli

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"underswell/internal/wizard"
)

// codeLife is how long a setup code is valid.
const codeLife = time.Hour

// wizardHint is up's extra line when the release's console is there.
const wizardHint = "next in a browser: underswell wizard prints a one-time setup link"

// upWizard is up's end with no project: with a recorded console v2 it names the wizard. It never goes on into it: up
// ends, so the installers and the guides' next commands, enroll and project add --open, find no lock held. An upgrade's
// backup makes the wizard refuse (wizardFresh), so with one it is not named.
func upWizard(ctx context.Context, std IO, env Env) {
	if env.Images.Console == "" {
		return
	}
	res, err := env.Runner.Run(ctx, docker("volume", "ls", "--quiet", "--filter=name=^"+upgradesVolume+"$"))
	if err == nil && res.Exit == 0 && strings.TrimSpace(res.Stdout) == upgradesVolume {
		return
	}
	fmt.Fprintln(std.Stdout, wizardHint)
}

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
		if code, err = wizard.NewCode(rand.Reader); err != nil {
			return err
		}
		hash, expires = wizard.HashHex(code), env.Now().UTC().Truncate(time.Second).Add(codeLife)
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
