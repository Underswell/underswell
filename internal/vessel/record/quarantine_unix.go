//go:build !windows

package record

import "os"

// quarantineMove renames one path into the quarantine directory; durability
// comes from quarantineFinish.
func quarantineMove(src, dst string) error {
	return os.Rename(src, dst)
}

// quarantineFinish fsyncs the quarantine directory, then the store directory,
// so every rename is durable.
func quarantineFinish(dir, root string) error {
	if err := SyncDir(dir); err != nil {
		return err
	}
	return SyncDir(root)
}
