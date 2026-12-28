package prep

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// goWatched are the files whose bytes a Go preparation must leave as they were: the module files and the workspace files.
var goWatched = []string{"go.mod", "go.sum", "go.work", "go.work.sum"}

// GoSnapshot is the sha256 of every module or workspace file under dir, by slash path. uw-prep takes it before the
// download and GoVerifyIn compares it after.
func GoSnapshot(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains(goWatched, d.Name()) {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		sum := sha256.Sum256(raw)
		out[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	return out, err
}

// GoVerify is the check after a Go download (the plan's "fail if the download changes go.mod or go.sum or supplies a missing
// checksum") of the cache at the path cache, which is opened with no-follow (a cache that is not there holds no module): see
// goVerify. uw-prep uses GoVerifyIn.
func GoVerify(work, cache string, before map[string]string) error {
	t, err := openRoot(cache)
	if errors.Is(err, errAbsent) {
		t, err = nil, nil
	}
	if err != nil {
		return err
	}
	return goVerify(work, t, before, nil)
}

// mapKeys is the union of the keys of two maps (b may be nil).
func mapKeys(a, b map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for _, m := range []map[string]string{a, b} {
			for k := range m {
				if !yield(k) {
					return
				}
			}
		}
	}
}
