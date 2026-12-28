package installcli

import (
	"context"
	"errors"
	"fmt"
)

// enroll creates the first console account. The password never passes through this command: it
// needs a terminal on stdin and hands it to uw-auth in a one-shot container. It refuses a machine
// that is not installed, and says so when the account already exists, before anything is typed.
func enroll(ctx context.Context, std IO, env Env) error {
	if err := env.Images.Check(); err != nil {
		return err
	}
	if env.Terminal == nil || env.Attach == nil || !env.Terminal() {
		return errors.New("enroll needs a terminal: the password is typed twice and is never read from a pipe or a file; " +
			"run underswell enroll in a terminal window")
	}
	if env.User == "" {
		return errors.New("the account's name could not be read: it names the first console account")
	}
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	if done, err := installed(ctx, env); err != nil {
		return err
	} else if !done {
		return errors.New("the installation is not finished: run underswell up first")
	}
	n, err := accounts(ctx, env)
	if err != nil {
		return err
	}
	if n > 0 {
		fmt.Fprintln(std.Stdout, "enroll: the first account already exists; nothing was changed. Sign in with it at "+env.Images.consoleURL()+
			" (this build creates only the first account)")
		return nil
	}
	return handOver(ctx, std, env)
}
