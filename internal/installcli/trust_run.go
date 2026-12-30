package installcli

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/imagetrust"
)

// trustRun is uw-auth images-SUB in a one-shot application container: no terminal and no stdin (nothing here is a
// secret), read-only, no capability, no new privileges, the installation's network namespace (the database at the
// loopback address) and uw-secrets read-only (the uw_auth password). Its output is read here, not passed through.
func trustRun(m Images, user string, a trustAsk) Cmd {
	args := []string{"run", "--rm", "--network=container:" + netContainer, "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--volume=uw-secrets:" + secretsDir + ":ro", m.App, "uw-auth", "images-" + a.sub}
	if a.sub != "list" {
		args = append(args, "--username", user, "--host", a.host)
	}
	if a.sub == "trust" {
		args = append(args, "--level", a.level, "--reason", a.reason)
	}
	return docker(append(args, "--pg-password-file", secretsDir+"/pg_auth_password", "--pg-host", "127.0.0.1",
		"--pg-port", "5434", "--pg-database", "underswell")...)
}

// trust runs the command on an installed machine with the database at the release's schema. The setting is
// recorded first; then daemon.json lists the host when its level is insecure-transport and does not otherwise.
func trust(ctx context.Context, std IO, env Env, rest []string) error {
	a, err := readTrust(rest)
	if err != nil {
		return err
	}
	switch a.sub {
	case "gc":
		return gcCommand(ctx, std, env, a)
	case "pin", "pinned", "deny":
		return pinsCommand(ctx, std, env, a)
	}
	if a.level == imagetrust.InsecureTransport && env.DaemonConfig == "" {
		return errors.New("images needs, for insecure-transport, the place of the daemon's daemon.json: it is not there")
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
	if err := startDatabase(ctx, env); err != nil {
		return err
	}
	if err := checkSchema(ctx, env); err != nil {
		return err
	}
	user := ""
	if a.sub != "list" {
		if user, err = accountName(ctx, env); err != nil {
			return err
		}
	}
	res, err := must(ctx, env.Runner, "images "+a.sub, trustRun(env.Images, user, a))
	if err != nil {
		return err
	}
	fmt.Fprint(std.Stdout, res.Stdout)
	if a.sub == "list" {
		return trustReport(ctx, std, env, res.Stdout)
	}
	return trustDaemon(std, env, a)
}
