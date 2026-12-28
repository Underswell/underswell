package installcli

import (
	"fmt"
	"strconv"
	"strings"
)

// restore is R4, only when the database is newer than the previous release's schema: the dump of
// the upgrade restored into a new database of the cluster, checked, given the grants of underswell,
// then the two names swapped in one statement. The migrated database is kept (AGENTS.md rule 6); no
// Down migration runs. A run that stopped leaves its copy, kept.
func (u *upgradeRun) restore() error {
	n, err := readDBVersion(u.ctx, u.env)
	switch {
	case err != nil:
		return err
	case n == u.to.Schema:
		u.say("restore: the database is at %d, the schema of %s: nothing to restore", n, u.to.Version)
		return nil
	case n < u.to.Schema || u.known("dump") == "":
		return fmt.Errorf("the database is at %d and %s runs on %d with the dump %q: nothing to restore from", n, u.to.Version, u.to.Schema, u.known("dump"))
	}
	stamp := u.env.Now().UTC().Format("20060102T150405Z")
	name, kept := keptName(u.to.Version, stamp), keptName(u.from.Version, stamp)
	info, err := u.postgres("read the database's grants", on(sqlDBInfo, "underswell"))
	w := strings.Fields(info)
	if err != nil || len(w) != 5 || !dbWord.MatchString(w[1]+w[2]+w[3]+w[4]) {
		return fmt.Errorf("the grants of underswell are not five words: %q %v", info, err)
	}
	create := fmt.Sprintf(on(sqlCreateCopy, name), w[1], w[2], w[3], w[4])
	if _, err := u.postgres("create the restored copy", create); err != nil {
		return err
	}
	if err := u.fact("restored-into", name); err != nil {
		return err
	}
	from := docker("run", "--rm", "--network=none", "--volume="+upgradesVolume+":/u:ro", "--entrypoint=cat", u.env.Images.App, "/u/"+u.known("dump"))
	into := docker("exec", "-i", dbContainer, "pg_restore", "--exit-on-error", "-p", "5434", "-U", "underswell", "-d", name)
	a, b, err := u.env.Runner.Pipe(u.ctx, from, into)
	if err != nil || a.Exit != 0 || b.Exit != 0 {
		return fmt.Errorf("the restore into %s did not end: %s %s %v; it is kept, underswell is unchanged", name, lastLine(a.Stderr), lastLine(b.Stderr), err)
	}
	res, err := must(u.ctx, u.env.Runner, "read the restored copy's version", psqlCmd(name, sqlVersion))
	if v := strings.TrimSpace(res.Stdout); err != nil || v != strconv.Itoa(u.to.Schema) {
		return fmt.Errorf("the restored copy %s is at %s, not %d: underswell is unchanged", name, v, u.to.Schema)
	}
	return u.swap(name, kept, info)
}
