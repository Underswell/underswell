package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// exclusionsRun is uw-auth exclusions-SUB in a one-shot application container: no terminal, no stdin, read-only, no capability,
// no new privileges, the installation's network namespace and uw-secrets read-only (the reader, ledger and uw_auth passwords).
func exclusionsRun(m Images, user, project, sub string, c Command) Cmd {
	args := []string{"run", "--rm", "--network=container:" + netContainer, "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--volume=uw-secrets:" + secretsDir + ":ro", m.App, "uw-auth", "exclusions-" + sub,
		"--project", project, "--secrets-dir", secretsDir, "--pg-password-file", secretsDir + "/pg_auth_password",
		"--pg-host", "127.0.0.1", "--pg-port", "5434", "--pg-database", "underswell"}
	args = append(args, "--username", user)
	if sub != "list" {
		if c.Value != "" {
			args = append(args, "--reason", c.Value)
		}
	}
	return docker(append(args, strings.Fields(c.Packages)...)...)
}

// exclusionsCommand runs project exclude and project exclusions on an installed machine with the database at the release's
// schema. The command is the first account's, a list too (env.User, as enroll), the way host; the project is the named one or the
// registered one.
func exclusionsCommand(ctx context.Context, std IO, env Env, c Command) error {
	sub := map[string]string{"": "add", "--remove": "remove", "--clear": "clear"}[c.Flag]
	if c.Name == "project exclusions" {
		sub = "list"
	}
	if env.User == "" {
		return errors.New("project exclude and project exclusions need the account's name, which names the first console account: it is not there")
	}
	project := c.Project
	if project == "" {
		reg, registered, err := LoadRegistration(env.StateDir)
		if err != nil {
			return err
		}
		if !registered {
			return errors.New("no project is registered: run underswell project add [NAME] FOLDER first, or give --project NAME")
		}
		project = reg.Name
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
	res, err := must(ctx, env.Runner, "project exclusions "+sub, exclusionsRun(env.Images, env.User, project, sub, c))
	if err != nil {
		return err
	}
	fmt.Fprint(std.Stdout, res.Stdout)
	return nil
}
