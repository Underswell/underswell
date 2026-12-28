package installcli

import (
	"errors"
	"path/filepath"
)

// handToRelease runs the command of the placed release v when this command is not it: the steps of an
// upgrade are the new release's own, which knows its images, migrations and checks. Its files are
// checked first: a command that is not the listed one is never run. It answers whether the run was
// handed over.
func handToRelease(env Env, v string, args []string) (bool, error) {
	p, err := readPlaced(releaseDir(env, v))
	if err != nil {
		return true, err
	}
	command := filepath.Join(p.Dir, "underswell")
	if samePath(env.Self, command) {
		return false, nil
	}
	if env.Exec == nil {
		return true, errors.New("this command cannot hand the run to " + command)
	}
	return true, env.Exec(command, args)
}

// samePath says whether a and b name the same file, links resolved.
func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}
