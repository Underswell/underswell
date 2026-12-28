package record

import (
	"os"
	"path/filepath"
	"sort"
)

// Prune keeps the newest keep execution directories under execRoot and removes the older ones; the
// directory named active is never removed. It removes only below execRoot.
func Prune(execRoot string, keep int, active string) error {
	entries, err := os.ReadDir(execRoot)
	if err != nil {
		return err
	}
	type dir struct {
		name string
		mod  int64
	}
	var dirs []dir
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !e.IsDir() || e.Name() == active {
			continue
		}
		dirs = append(dirs, dir{e.Name(), info.ModTime().UnixNano()})
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].mod > dirs[j].mod })
	for i, d := range dirs {
		if i < keep {
			continue
		}
		if err := os.RemoveAll(filepath.Join(execRoot, d.name)); err != nil {
			return err
		}
	}
	return nil
}
