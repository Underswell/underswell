package prep

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// GoVerifyIn is GoVerify of the module cache mods below the cache root out, except that a module whose go.mod line alone
// go.sum holds is removed (go.mod file kept) and named in the result. The walk is openTree's: no component is a link, and it
// comes first, before anything of work or of the cache is read. Any error, also of a removal, refuses the preparation.
func GoVerifyIn(work, out, mods string, before map[string]string) ([]string, error) {
	if err := CheckDirs([]string{mods}, nil, nil); err != nil {
		return nil, err
	}
	t, err := openTree(out, mods+"/cache/download", false)
	if err != nil {
		return nil, err
	}
	var drop []goDrop
	if err := goVerify(work, t, before, &drop); err != nil || len(drop) == 0 {
		return nil, err
	}
	m, err := openTree(out, mods, false)
	if err != nil {
		return nil, err
	}
	defer closeTree(m)
	return goDropModules(m, drop)
}

// goVerify checks that no module or workspace file of work was changed, created or removed since before, and that the hash of
// every module the cache t holds is a line of the go.sum of the root of work (every go.sum is read by its grammar, but go takes
// the lock of the main module only: a go.sum below the root names nothing). It closes t, which may be nil.
func goVerify(work string, t cacheTree, before map[string]string, drop *[]goDrop) error {
	defer closeTree(t)
	after, err := GoSnapshot(work)
	if err != nil {
		return err
	}
	for _, p := range slices.Sorted(mapKeys(before, after)) {
		if before[p] != after[p] {
			return errors.New("the download changed " + p + ": a Go preparation takes go.mod and go.sum as they are")
		}
	}
	sums := map[string]string{}
	for _, p := range slices.Sorted(mapKeys(after, nil)) {
		if filepath.Base(p) != "go.sum" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(work, p))
		if err != nil {
			return err
		}
		m, err := ParseGoSum(string(raw))
		if err != nil {
			return errors.New(p + ": " + err.Error())
		}
		if p == "go.sum" {
			sums = m
		}
	}
	return goTreeSums(t, sums, drop)
}
