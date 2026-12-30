package installcli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// wizardLockName is the setup wizard's lock in the state directory: the wizard holds it exclusive for its whole run;
// up, down, enroll and project add hold it shared, so they never refuse each other. It is not the upgrade lock: a
// rollback runs up as a child while it holds that one.
const wizardLockName = "wizard.lock"

const (
	wizardBusy = "another underswell command runs: nothing was changed; next: run underswell wizard when it ends"
	wizardHeld = "the setup wizard runs (PID %s): nothing was changed; next: finish it in the browser, or stop underswell wizard with Ctrl-C"
)

// holdWizardLock takes the lock of dir without waiting. The returned function lets it go; it is never nil.
func holdWizardLock(dir string, exclusive bool) (func(), error) {
	none := func() {}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return none, err
	}
	f, err := os.OpenFile(filepath.Join(dir, wizardLockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return none, err
	}
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	if err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB); err != nil {
		pid, _ := io.ReadAll(f)
		f.Close()
		if exclusive {
			return none, errors.New(wizardBusy)
		}
		return none, fmt.Errorf(wizardHeld, strings.TrimSpace(string(pid)))
	}
	if exclusive {
		if err := f.Truncate(0); err == nil {
			f.WriteAt([]byte(strconv.Itoa(os.Getpid())+newline), 0)
		}
	}
	return func() { f.Close() }, nil
}

// wizardHolds says whether underswell wizard runs: its lock cannot be shared. It creates nothing.
func wizardHolds(env Env) bool {
	f, err := os.Open(filepath.Join(env.StateDir, wizardLockName))
	if err != nil {
		return false
	}
	defer f.Close()
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}
