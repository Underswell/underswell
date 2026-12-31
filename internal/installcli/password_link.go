package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"underswell/internal/onekey"
)

// passwordLinkCmd is uw-auth password-link in a one-shot application container: no terminal, read-only, no capability.
func passwordLinkCmd(m Images, user string) Cmd {
	return docker("run", "--rm", "--log-driver=none", "--network=container:"+netContainer, "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--volume=uw-secrets:"+secretsDir+":ro", m.App, "uw-auth", "password-link",
		"--username="+user, "--pg-password-file", secretsDir+"/pg_auth_password",
		"--pg-host", "127.0.0.1", "--pg-port", "5434", "--pg-database", "underswell")
}

// passwordLink prints the address by which an account chooses a new password: the way in when nobody signed in can make
// one, as for the first account. Without a name it is the first account's. The key is in the address alone, after #,
// which no browser sends; only its digest is stored.
func passwordLink(ctx context.Context, std IO, env Env, user string) error {
	again := "underswell password-link" // the same command: without her name it is the first account's
	if user != "" {
		again += " --user " + user
	}
	if err := env.Images.Check(); err != nil {
		return err
	}
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	if done, err := installed(ctx, env); err != nil {
		return err
	} else if !done {
		return errors.New("the installation is not finished: run underswell up first")
	}
	// Known limit: a console placed and a server not started again since serves the former one, and the link does not open.
	if env.Images.Console == "" {
		return errors.New("no link was made: the console of this installation cannot open one; place a console that has the password page " +
			"with underswell console DIR sha256:DIGEST, then run underswell down, underswell up and " + again + " again")
	}
	ctx, cancel := context.WithTimeout(ctx, linkLimit)
	defer cancel()
	unlock, err := holdSwitch(env)
	if err != nil {
		return err
	}
	defer unlock()
	if err := owedUpgrade(env, "no link is made"); err != nil {
		return err
	}
	if user == "" {
		if user, err = accountName(ctx, env); err != nil {
			return err
		}
	}
	res, err := env.Runner.Run(ctx, passwordLinkCmd(env.Images, user))
	if err != nil {
		return fmt.Errorf("make the link: docker did not finish: %w; %s", err, linkUnknown(again))
	}
	if strings.Contains(res.Stderr, "was not stored in the record") {
		fmt.Fprintln(std.Stderr, "warning: the result of this command was not stored in the record of who did what")
	}
	if res.Exit != 0 { // uw-auth says whether anything was changed
		said := res.Stderr
		if before, _, ok := strings.Cut(said, "uw-auth: the result was not stored"); ok && strings.TrimSpace(before) != "" {
			said = before
		}
		return fmt.Errorf("make the link: docker exited %d: %s", res.Exit, lastLine(said))
	}
	key := strings.TrimSpace(res.Stdout)
	if !onekey.ParseCode(key) {
		return errors.New("make the link: uw-auth did not answer one key; " + linkUnknown(again))
	}
	if _, err := fmt.Fprintf(std.Stdout, "Open this address within 1 hour and choose the new password of %s. It works once, and ends the link made before it:\n"+
		"  %s#link=%s\nIt opens %s; from another machine, through the SSH tunnel to the same port.\n"+
		"The address opens once the server has started with that console: after underswell console, run underswell down and underswell up.\n",
		user, env.Images.consoleURL(), key, signInAt(env)); err != nil {
		return fmt.Errorf("the address could not be written: %w; run %s again", err, again)
	}
	return nil
}

// linkLimit bounds the whole command.
const linkLimit = 2 * time.Minute

func linkUnknown(again string) string {
	return "it is not known whether a link was made and the former one ended: run " + again + " again, only the newest works"
}
