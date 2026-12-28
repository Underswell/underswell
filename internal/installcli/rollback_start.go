package installcli

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// startOld is R6: the previous release's own command runs up (it knows its own composition and
// images, and step 0); then H1, H5 and H6 against the previous release's values.
func (u *upgradeRun) startOld() error {
	res, err := u.env.Runner.Run(u.ctx, Cmd{Name: filepath.Join(releaseDir(u.env, u.to.Version), "underswell"), Args: []string{"up"}})
	if err != nil {
		return err
	}
	u.sayEach(u.to.Version+" up", res.Stdout)
	if res.Exit != 0 {
		return fmt.Errorf("%s up refused: %s", u.to.Version, lastLine(res.Stderr))
	}
	var miss []string
	if n, err := readDBVersion(u.ctx, u.env); err != nil || n != u.to.Schema {
		miss = append(miss, fmt.Sprintf("H5 the database is at %d", n))
	}
	_, registered, err := LoadRegistration(u.env.StateDir)
	if err != nil {
		return err
	}
	if registered {
		u.env.Sleep(10 * time.Second)
		_, digest, _ := strings.Cut(u.to.Images[2], "@")
		if got, err := u.reading("inspect the application", docker("inspect", "--format", "{{.State.Running}} {{.Image}} {{.RestartCount}}", appContainer)); err != nil {
			miss = append(miss, "H1 "+err.Error())
		} else if got != "true "+digest+" 0" {
			miss = append(miss, "H1 the application is "+got)
		}
		if got, err := u.reading("inspect the delivery watch", docker("inspect", "--format", "{{.State.Running}}", deliverContainer)); err != nil {
			miss = append(miss, "H6 "+err.Error())
		} else if got != "true" {
			miss = append(miss, "H6 the delivery watch is not running")
		}
		if u.known("mode") != "after-landing" && u.known("no-compare") != "yes" {
			project, _, err := u.bundleProject(u.known("upgrade"), u.known("bundle-project"))
			heads := ""
			if err == nil {
				heads, err = u.heads(project)
			}
			if err != nil {
				miss = append(miss, "H6 "+err.Error())
			} else if heads != u.known("heads-sha256") {
				miss = append(miss, "H6 the project volume's refs are not the bundle's")
			}
		}
	}
	if len(miss) > 0 {
		return fmt.Errorf("health: %s", strings.Join(miss, "; "))
	}
	return nil
}

// upInRollback lets the previous release's up run under an open rollback that entered started:
// R6 runs it. Any other open journal still refuses up.
func upInRollback(dir string, c Command) bool {
	j, open, err := LoadJournal(dir)
	return err == nil && open && c.Name == "up" && j.Kind == "rollback" && j.Entered == "started" && j.Done != "started" && j.To == version
}
