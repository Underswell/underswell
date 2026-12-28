package installcli

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// migrate is M with the application stopped: M1 (the dump there with its SHA-256, no other session,
// the rows and the current model assignment read), made again on every run while the database is still
// at the version the upgrade found, whatever the journal holds; then uw-migrate, the single approved
// path (widened it), in one-shot containers of the new application image: --probe, then --apply, whose
// every line is checked; then the read-backs. A database at this release's schema is read back only.
func (u *upgradeRun) migrate() error {
	if err := u.removeApply(); err != nil {
		u.pending = u.reapply // the earlier apply may live
		return err
	}
	if err := u.oldStopped(); err != nil {
		return err
	}
	if err := u.noSessions(); err != nil { // before the version: a left uw-migrate may commit meanwhile
		u.pending = u.reapply
		return err
	}
	n, err := readDBVersion(u.ctx, u.env)
	if err != nil {
		return err
	}
	if strconv.Itoa(n) == u.known("from-schema") {
		if err := u.beforeMigration(); err != nil {
			return err
		}
	}
	if n == schema {
		u.say("migrate: the database is at %d, nothing to apply", n)
		return u.readBack()
	}
	res, err := u.env.Runner.Run(u.ctx, migrateCmd(u.env.Images, "--probe", u.id))
	if err != nil {
		return err
	}
	u.sayEach("migrate", res.Stdout)
	if res.Exit != 0 {
		return fmt.Errorf("the probe refused: %s; nothing was migrated", lastLine(res.Stderr))
	}
	if err := u.noSessions(); err != nil { // once more: M1 takes time
		return err
	}
	res, err = u.env.Runner.Run(u.ctx, migrateCmd(u.env.Images, "--apply", u.id))
	if err != nil || res.Exit < 0 { // cut, cancelled or timed out: the apply may still live
		u.pending = true
		return cmp.Or(err, errors.New("uw-migrate --apply was cut"))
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

// applyContainer and the upgrade's ID name the container that applies the migrations.
const applyContainer = "uw-migrate-apply-"

// migrateCmd runs uw-migrate in the shared network namespace with the secrets volume read-only, as
// setupCmd runs uw-setup: it reads the owner's password from its file there.
func migrateCmd(m Images, mode, id string) Cmd {
	args := []string{"run", "--rm"}
	if mode == "--apply" {
		args = append(args, "--name="+applyContainer+id)
	}
	return docker(append(args, "--network=container:"+netContainer, "--volume=uw-secrets:"+secretsDir+":ro", m.App,
		"uw-migrate", mode, "--password-file", secretsDir+"/pg_owner_password", "--host", "127.0.0.1", "--port", "5434")...)
}

// sayEach prints every line of text after the step's name.
func (u *upgradeRun) sayEach(step, text string) {
	for _, line := range strings.Split(strings.TrimSpace(text), newline) {
		if line != "" {
			u.say("%s: %s", step, line)
		}
	}
}
