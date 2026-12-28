//go:build !windows

package record

import (
	"errors"
	"os"
	"path/filepath"
)

// clearRecord removes the slot, then fsyncs the directory so the removal is
// durable. An absent slot is already clear.
func clearRecord(dir string) error {
	if err := os.Remove(filepath.Join(dir, "active.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return SyncDir(dir)
}
