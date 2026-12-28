package sourcedriver

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// verify checks the result as the table's last row says: HEAD is exactly the base, every index
// entry is an ordinary one, and the checkout is clean through a fresh index, ignored and
// untracked files included.
func (d *driver) verify(work func(...string) []string, base string) error {
	const step = "verify source result"
	head, err := d.output(step, nil, work("rev-parse", "--verify", "HEAD"))
	if err != nil {
		return err
	}
	if strings.TrimSpace(head) != base {
		return fmt.Errorf("%s: HEAD is not the pinned base", step)
	}
	if err := d.indexFlags(step, work("ls-files", "-v")); err != nil {
		return err
	}
	// A fresh index from the pinned tree carries no stat data, so the status below reads every
	// file's bytes instead of trusting the checkout index's stat cache, as the sandbox's
	// checkWorktree does (internal/sandbox/source.go, readTreeArgs).
	if _, err := d.output(step, nil, work("read-tree", base)); err != nil {
		return err
	}
	status, err := d.output(step, nil, work("status", "--porcelain=v1", "--untracked-files=all", "--ignored"))
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("%s: the checkout differs from the pinned base", step)
	}
	return nil
}

// treeBytes is the size of every regular file under root, without following symlinks.
func treeBytes(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		info, err := d.Info()
		if err == nil {
			total += info.Size()
		}
		return err
	})
	return total, err
}
