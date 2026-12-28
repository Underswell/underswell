package installcli

import (
	"fmt"
	"strings"
)

// migrate is M with the application stopped: M1 once (the dump there with its SHA-256, no other
// session, the rows and the current model assignment read), then uw-migrate, the single approved
// path (widened it), in one-shot containers of the new application image: --probe, then --apply,
// whose every line is checked; then the read-backs. A database at this release's schema is read
// back only.
func (u *upgradeRun) migrate() error {
	if u.known("rows") == "" {
		if err := u.beforeMigration(); err != nil {
			return err
		}
	}
	n, err := readDBVersion(u.ctx, u.env)
	if err != nil {
		return err
	}
	if n == schema {
		u.say("migrate: the database is at %d, nothing to apply", n)
		return u.readBack()
	}
	res, err := u.env.Runner.Run(u.ctx, migrateCmd(u.env.Images, "--probe"))
	if err != nil {
		return err
	}
	u.sayEach("migrate", res.Stdout)
	if res.Exit != 0 {
		return fmt.Errorf("the probe refused: %s; nothing was migrated", lastLine(res.Stderr))
	}
	if res, err = u.env.Runner.Run(u.ctx, migrateCmd(u.env.Images, "--apply")); err != nil {
		return err
	}
	u.sayEach("migrate", res.Stdout)
	want := fmt.Sprintf("uw-migrate: the database is at version %d", n) + newline
	for step := n + 1; step <= schema; step++ {
		want += fmt.Sprintf("uw-migrate: applied migration %03d; the database is at version %d", step, step) + newline
	}
	if res.Exit != 0 || res.Stdout != want {
		return fmt.Errorf("uw-migrate did not apply %d to %d as it should: %s", n+1, schema, lastLine(res.Stderr+res.Stdout))
	}
	return u.readBack()
}

// migrateCmd runs uw-migrate in the shared network namespace with the secrets volume read-only, as
// setupCmd runs uw-setup: it reads the owner's password from its file there.
func migrateCmd(m Images, mode string) Cmd {
	return docker("run", "--rm", "--network=container:"+netContainer, "--volume=uw-secrets:"+secretsDir+":ro", m.App,
		"uw-migrate", mode, "--password-file", secretsDir+"/pg_owner_password", "--host", "127.0.0.1", "--port", "5434")
}

// sayEach prints every line of text after the step's name.
func (u *upgradeRun) sayEach(step, text string) {
	for _, line := range strings.Split(strings.TrimSpace(text), newline) {
		if line != "" {
			u.say("%s: %s", step, line)
		}
	}
}
