//go:build !windows

package record

import (
	"os"
	"path/filepath"
)

// publishAtomic renames the staged file over dst, then fsyncs the parent
// directory so the rename is durable.
func publishAtomic(src, dst string) error {
	if err := os.Rename(src, dst); err != nil {
		return err
	}
	return SyncDir(filepath.Dir(dst))
}
