package installcli

import (
	"fmt"
	"strconv"
	"strings"
)

// room is V6: the file system of the daemon's data holds more than the database twice (the dump,
// and a rollback's restored copy) and the project volume once (its bundle).
func (u *upgradeRun) room() error {
	size, err := sqlInt(u.ctx, u.env, "read the database size", sqlDatabaseSize)
	if err != nil {
		return err
	}
	repo := int64(0)
	if project, registered, err := LoadRegistration(u.env.StateDir); err != nil {
		return err
	} else if registered {
		res, err := must(u.ctx, u.env.Runner, "measure the project volume", docker("run", "--rm", "--network=none",
			"--volume="+project.Volume()+":/r:ro,nocopy", "--entrypoint=du", u.env.Images.App, "-sb", "/r"))
		if err != nil {
			return err
		}
		if f := strings.Fields(res.Stdout); len(f) > 0 {
			repo, _ = strconv.ParseInt(f[0], 10, 64)
		}
	}
	res, err := must(u.ctx, u.env.Runner, "read the daemon's data directory", docker("info", "--format", "{{.DockerRootDir}}"))
	if err != nil {
		return err
	}
	root := strings.TrimSpace(res.Stdout)
	free, err := u.env.DiskFree(root)
	if err != nil {
		return err
	}
	need := uint64(2*size + repo)
	if free <= need {
		return fmt.Errorf("less than %d MiB free under %s: the backup and a rollback's copy need it", need>>20, root)
	}
	u.say("room: %d MiB free under %s, %d MiB needed", free>>20, root, need>>20)
	return nil
}
