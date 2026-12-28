package engine

import (
	"errors"
	"maps"
	"path"
	"slices"

	"underswell/internal/prep"
	"underswell/internal/toolchain"
)

// refusedLock gives a lock refusal of the prep readers as the refusal of a file and a line, as rustSources does.
func refusedLock(file string, err error) error {
	var le *prep.LockError
	if errors.As(err, &le) {
		return &toolchain.Refusal{What: le.What, File: file, Line: le.Line, Why: le.Msg}
	}
	return err
}

// goSources is the check of the Go lock, asked at the plan and again at the recipe (so that a plan built by hand cannot
// skip it): the root go.mod must be among the files, every go.mod is read by its grammar and its replacements stay in the
// repository with a go.mod of their own, every go.sum is read by its grammar, and the requirements of the root go.mod and of
// every go.mod that a replacement of the root puts in the place of a requirement (go downloads what those require too) have
// both of their hashes in the root go.sum (the replacement's, when replaced). The refusal names the file and the line,
// before any container and any model token.
func goSources(data map[string][]byte) error {
	if err := goNames(nil, data); err != nil {
		return err
	}
	hasMod := func(dir string) bool { _, ok := data[path.Join(dir, "go.mod")]; return ok }
	if !hasMod(".") {
		return &toolchain.Refusal{What: "the go.mod", File: "go.mod", Line: 1, Why: "a Go preparation reads the go.mod at the root of the repository, and the plan has none"}
	}
	mods := map[string][]prep.GoReq{}
	var repls []prep.GoReplace
	for _, name := range slices.Sorted(maps.Keys(data)) {
		switch path.Base(name) {
		case "go.mod":
			rq, rp, err := prep.GoModCheck(path.Dir(name), string(data[name]), hasMod)
			if err != nil {
				return refusedLock(name, err)
			}
			mods[name] = rq
			if name == "go.mod" {
				repls = rp
			}
		case "go.sum":
			if _, err := prep.ParseGoSum(string(data[name])); err != nil {
				return refusedLock(name, err)
			}
		}
	}
	raw, haveSum := data["go.sum"]
	sums, _ := prep.ParseGoSum(string(raw))
	name, err := prep.GoSumReach(mods, repls, sums, prep.GoModulePath(string(data["go.mod"])))
	switch {
	case err != nil && !haveSum:
		return &toolchain.Refusal{What: "the go.sum", File: "go.sum", Line: 1, Why: "a Go preparation downloads exactly the modules go.sum names, and the plan has none"}
	case err != nil:
		return refusedLock(name, err)
	}
	return nil
}
