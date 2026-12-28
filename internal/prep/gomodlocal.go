package prep

import (
	"path"
	"slices"
	"strings"
)

// GoLocalDirs are the directories of the repository (slash paths, cleaned) that the replacements of the root go.mod put in
// the place of reqs: go reads the go.mod of such a directory and downloads what it requires, so its requirements need their
// lines in the root go.sum as well. Only the root's replacements apply to a module that is not the main one.
func GoLocalDirs(reqs []GoReq, repls []GoReplace) []string {
	var out []string
	for _, q := range reqs {
		if mod, _, local := goEffective(q, repls); local {
			out = append(out, path.Clean(mod))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// GoModulePath is the module path a go.mod names with its module directive, or "" when it names none: a requirement of that
// path is the main module itself and is not downloaded.
func GoModulePath(mod string) string {
	for _, l := range strings.Split(mod, nl) {
		if w, why := goTokens(l); why == "" && len(w) == 2 && w[0] == "module" && w[1] != "(" {
			return w[1]
		}
	}
	return ""
}

// GoSumReach checks the requirements of the root go.mod (mods["go.mod"], mods holds the requirements of every go.mod by its
// path) and of every go.mod that a replacement of the root puts in the place of a requirement, and of the ones those replace in
// turn, against sums with the root's replacements: a requirement of the module self (the main one) is no download. It gives
// the path of the go.mod whose requirement has not its lines, with the refusal.
func GoSumReach(mods map[string][]GoReq, repls []GoReplace, sums map[string]string, self string) (string, error) {
	todo, seen := []string{"go.mod"}, map[string]bool{}
	for len(todo) > 0 {
		name := todo[0]
		todo = todo[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		reqs := slices.DeleteFunc(slices.Clone(mods[name]), func(q GoReq) bool { return q.Path == self })
		if err := GoSumCheck(reqs, repls, sums); err != nil {
			return name, err
		}
		for _, dir := range GoLocalDirs(reqs, repls) {
			todo = append(todo, path.Join(dir, "go.mod"))
		}
	}
	return "", nil
}
