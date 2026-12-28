package record

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrLocked is a second runner process on the same state directory.
var ErrLocked = errors.New("record: another runner holds the state lock")

// Store is the state directory of one runner, held under its exclusive lock.
type Store struct {
	Dir  string
	lock *os.File
}

// Open takes the state lock and proves the directory takes a durable write.
func Open(dir string) (*Store, error) {
	f, err := openStateLock(dir)
	if err != nil {
		return nil, err
	}
	s := &Store{Dir: dir, lock: f}
	if err := WriteAtomic(dir, ".probe", []byte("probe"), 0o600); err != nil {
		s.Close()
		return nil, fmt.Errorf("record: the state directory is not writable: %w", err)
	}
	os.Remove(filepath.Join(dir, ".probe"))
	return s, nil
}

func openStateLock(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("record: the state directory is not writable: %w", err)
	}
	if err := lockRecord(f); err != nil {
		f.Close()
		return nil, ErrLocked
	}
	return f, nil
}

// Close releases the lock.
func (s *Store) Close() error { return s.lock.Close() }

// Load reads the slot. An absent record is (State{}, false, nil); anything unreadable is ErrCorrupt.
func (s *Store) Load() (State, bool, error) { return Read(s.Dir) }

// Save writes the slot atomically.
func (s *Store) Save(st State) error {
	if !Known(st.Phase) || st.ConnID == "" {
		return fmt.Errorf("record: phase %q or connection missing", st.Phase)
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return WriteAtomic(s.Dir, "active.json", b, 0o600)
}

// Clear removes the slot durably: the runner is idle.
func (s *Store) Clear() error { return clearRecord(s.Dir) }
