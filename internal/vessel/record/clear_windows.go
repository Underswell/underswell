package record

import (
	"errors"
	"os"
	"path/filepath"
)

// clearRecord retires the slot with a write-through move, so the removal is
// flushed to the volume before it returns.
func clearRecord(dir string) error {
	return clearWith(dir, publishAtomic)
}

// clearWith moves the slot onto the scratch name with move, then drops the
// scratch file. A missing slot counts as clear only when dir itself exists;
// every other failure is returned unchanged. A scratch file left behind by an
// interrupted clear is replaced and removed by the next Open.
func clearWith(dir string, move func(string, string) error) error {
	probe := filepath.Join(dir, ".probe")
	if err := move(filepath.Join(dir, "active.json"), probe); err != nil {
		return ignoreMissingSlot(dir, err)
	}
	os.Remove(probe)
	return nil
}

func ignoreMissingSlot(dir string, err error) error {
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
		return err
	}
	return nil
}
