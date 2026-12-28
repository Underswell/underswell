package pkgsource

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// The exclusion between the writers of a source's credential is an exclusive flock(2) on the lock file
// <dir>/.<id>.lock (mode 0600, empty, created if missing, never deleted), taken after the id is checked and before the
// value is staged, held until after the directory sync (or the cleanup of a failed change), released by close. A
// holder that dies releases it and never publishes later. Every writer, the CLI and the server, shares the directory
// and so the lock; flock is not relied on over a network filesystem (the installer's directory is local).

// lockPoll is the pause between two tries of a held lock; lockBusy is called at each try that finds it held.
const lockPoll = 20 * time.Millisecond

var lockBusy = func() {}

// Only the ordered Service calls Lock (a guard keeps it so). Lock waits for the exclusive lock of the source id
// and returns its release, which may be called twice. The wait ends with ctx; an error names the source and never
// a value.
func (d Dir) Lock(ctx context.Context, id string) (func(), error) {
	if err := d.check(id); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(d.Path, "."+id+".lock"), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err == nil {
		err = f.Chmod(0o600)
	}
	if err != nil {
		if f != nil {
			_ = f.Close()
		}
		return nil, errors.New("secrets: the lock file of " + id + " could not be opened")
	}
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = f.Close()
			return nil, errors.New("secrets: the lock of " + id + " could not be taken")
		}
		lockBusy()
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, fmt.Errorf("secrets: the wait for the lock of %s ended: %w", id, ctx.Err())
		case <-time.After(lockPoll):
		}
	}
	var once sync.Once
	return func() { once.Do(func() { _ = f.Close() }) }, nil
}
