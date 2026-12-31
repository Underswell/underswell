package installcli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// lockName is the upgrade lock in the state directory: upgrade and rollback hold it for the whole
// run. It is the command's own host-file lock, not the engine's.
const lockName = "upgrade.lock"

// holdLock takes the lock of dir, or refuses with the PID that holds it. The returned function
// lets it go.
func holdLock(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		pid, _ := io.ReadAll(f)
		f.Close()
		if other, ok := strings.CutSuffix(strings.TrimSpace(string(pid)), switchMark); ok {
			return nil, lockHeld(fmt.Sprintf("another command changes the active project or starts the application (PID %s): nothing was changed", other))
		}
		return nil, lockHeld(fmt.Sprintf("another upgrade or rollback runs (PID %s): nothing was changed", strings.TrimSpace(string(pid))))
	}
	if err := f.Truncate(0); err == nil {
		f.WriteAt([]byte(strconv.Itoa(os.Getpid())+newline), 0)
	}
	return func() { f.Close() }, nil
}

// lockHeld is the refusal of a lock that another command holds.
type lockHeld string

func (e lockHeld) Error() string { return string(e) }

// holdProject is one project's lock around a sync and an adoption, through the update of the branch.
func holdProject(dir, name string) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "project-"+name+".lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("another sync or adoption of %s runs: nothing was changed", name)
	}
	return func() { f.Close() }, nil
}

// switchMark ends the PID in the lock file when its holder is no upgrade and no rollback.
const switchMark = " switch"

// holdSwitch is the upgrade's lock for a command that changes the active project or starts its application: an open
// upgrade or rollback is read under the lock, and refused. A run that holds the lock already does not take it again.
func holdSwitch(env Env) (func(), error) {
	if env.locked {
		return func() {}, nil
	}
	unlock, err := holdLock(env.StateDir)
	if err != nil {
		return nil, err
	}
	if err := refuseOpen(env.StateDir); err != nil {
		unlock()
		return nil, err
	}
	// Best effort: without the mark a refused upgrade is only told less exactly who holds the lock.
	_ = os.WriteFile(filepath.Join(env.StateDir, lockName), []byte(strconv.Itoa(os.Getpid())+switchMark+newline), 0o600)
	return unlock, nil
}

// refuseOpen is the answer of a command that changes or starts something while an upgrade or a
// rollback is open: nothing is run.
func refuseOpen(dir string) error {
	j, open, err := LoadJournal(dir)
	if err != nil || !open {
		return err
	}
	return fmt.Errorf("%s: nothing was changed; next: underswell upgrade (resume) or underswell rollback", j.openLine())
}

// changes says whether the command changes or starts something: profile, port and limits with no
// value only read.
func changes(c Command) bool {
	switch c.Name {
	case "up", "down", "wizard", "enroll", "password-link", "login", "project add", "project open", "project say", "project deliver", "project sync", "project exclude", "sources":
		return true
	case "profile", "port", "limits", "console":
		return c.Value != ""
	case "images":
		return c.Value != "list"
	}
	return false
}
