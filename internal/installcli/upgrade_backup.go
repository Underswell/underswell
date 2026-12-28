package installcli

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// backUp is B, with the application stopped: the database's dump, the project volume's bundle and
// the records. A backup that is there with its recorded SHA-256 is not taken again; another run's
// files are taken under new names, and a partial file is kept.
func (u *upgradeRun) backUp() error {
	if _, err := must(u.ctx, u.env.Runner, "create the volume "+upgradesVolume, docker("volume", "create", upgradesVolume)); err != nil {
		return err
	}
	k, _ := strconv.Atoi(u.known("backup-run"))
	if err := u.fact("backup-run", strconv.Itoa(k+1)); err != nil {
		return err
	}
	if !u.dumpHeld() {
		if err := u.dump(fmt.Sprintf("%s/database-%d.dump", u.id, k+1)); err != nil {
			return err
		}
	}
	if err := u.bundle(fmt.Sprintf("%s/repository-%d.bundle", u.id, k+1)); err != nil {
		return err
	}
	return u.copyRecords()
}

// dumpHeld says that the dump named in the journal is there with the SHA-256 recorded for it.
func (u *upgradeRun) dumpHeld() bool {
	sum := u.known("dump-sha256")
	return sum != "" && u.volumeSum(u.known("dump")) == sum
}

// dump is B1: pg_dump in the database container piped into a one-shot container that writes the new
// file name in the volume (never over a file); the bytes pass through a kernel pipe only. The dump must
// hold a TABLE DATA entry for every ordinary table of the schema, counted just before.
func (u *upgradeRun) dump(name string) error {
	n, err := readDBVersion(u.ctx, u.env)
	if err != nil {
		return err
	}
	if strconv.Itoa(n) != u.known("from-schema") {
		return fmt.Errorf("the database is at %d, not %s: nothing was backed up", n, u.known("from-schema"))
	}
	tables, err := sqlInt(u.ctx, u.env, "count the tables", sqlTables)
	if err != nil {
		return err
	}
	began := u.env.Now()
	from := docker("exec", dbContainer, "pg_dump", "-Fc", "-p", "5434", "-U", "underswell", "-d", "underswell")
	if err := u.write(from, name); err != nil {
		return err
	}
	res, err := must(u.ctx, u.env.Runner, "list the dump", docker("run", "--rm", "--network=none", "--volume="+upgradesVolume+":/u:ro",
		"--entrypoint=pg_restore", u.env.Images.DB, "--list", "/u/"+name))
	if err != nil {
		return err
	}
	data := int64(strings.Count(res.Stdout, " TABLE DATA "))
	sum := u.volumeSum(name)
	if data != tables || sum == "" {
		return fmt.Errorf("the dump %s holds %d tables' data of %d: it is kept, nothing was migrated", name, data, tables)
	}
	u.say("backup: %s, %d tables, %s, in %s", name, data, sum, u.env.Now().Sub(began).Round(time.Second))
	for _, f := range [][2]string{{"dump", name}, {"dump-sha256", sum}, {"dump-time", began.UTC().Format(time.RFC3339)}} {
		if err := u.fact(f[0], f[1]); err != nil {
			return err
		}
	}
	return nil
}
