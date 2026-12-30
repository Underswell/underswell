package installcli

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// sourcesCmd is uw-auth sources-SUB in a one-shot application container: -i without a terminal, read-only, no
// capability, no new privileges, the installation's network namespace (the database at the loopback address),
// uw-secrets read-only (the uw_auth password) and the source-secrets volume read-write (pkgsource's one writer).
func sourcesCmd(m Images, user, sub string, flags, binds []string) Cmd {
	args := append([]string{"run", "--rm", "-i", "--network=container:" + netContainer, "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--volume=uw-secrets:" + secretsDir + ":ro", "--volume=" + sourceVolume + ":" + sourcesDir}, binds...)
	args = append(args, m.App, "uw-auth", "sources-"+sub, "--username", user, "--secrets-dir", sourcesDir,
		"--pg-password-file", secretsDir+"/pg_auth_password", "--pg-host", "127.0.0.1", "--pg-port", "5434", "--pg-database", "underswell")
	return docker(append(args, flags...)...)
}

// sources runs the command on an installed machine with the database at the release's schema; the change is the
// first account's, by the name the database holds for it, the way host.
func sources(ctx context.Context, env Env, rest []string) error {
	if err := env.Images.Check(); err != nil {
		return err
	}
	flags, binds, err := sourceArgs(rest[1:])
	if err != nil {
		return err
	}
	if slices.Contains(flags, "--secret-stdin") && (env.Terminal == nil || env.Terminal()) {
		return errors.New("--secret-stdin reads a pipe, not a terminal, which would show the value: pipe it in, or use --secret-file FILE")
	}
	if env.Attach == nil {
		return errors.New("sources runs uw-auth on this command's streams: they are not there")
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
	user, err := accountName(ctx, env)
	if err != nil {
		return err
	}
	code, err := env.Attach(ctx, sourcesCmd(env.Images, user, rest[0], flags, binds))
	switch {
	case err != nil:
		return fmt.Errorf("docker could not be run: %w", err)
	case code == 2:
		return errors.New("uw-auth refused the flags (the line above says why): nothing was changed")
	case code != 0:
		return fmt.Errorf("the sources container ended with exit %d: the line above, from uw-auth, says why", code)
	}
	return nil
}
