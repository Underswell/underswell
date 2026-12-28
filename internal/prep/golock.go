package prep

import "path"

// GoModCheck reads the go.mod that stands in dir (a slash path of the repository, . for its root) and refuses a replace
// directive whose directory leaves the repository or has no go.mod among the inputs (hasMod says which directories
// have one): the preparation has no such module, and the sandbox none either. It gives the requirements and replacements.
func GoModCheck(dir, mod string, hasMod func(string) bool) ([]GoReq, []GoReplace, error) {
	reqs, repls, err := ParseGoMod(mod)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range repls {
		if !goDirPath(r.New) {
			continue
		}
		to := path.Join(dir, r.New)
		switch {
		case r.New[0] == '/' || to == ".." || len(to) > 2 && to[:3] == "../":
			return nil, nil, &LockError{Line: r.Line, What: "the replace directive to " + r.New, Msg: "it names a directory outside the repository, which the preparation and the sandbox do not have"}
		case !hasMod(to):
			return nil, nil, &LockError{Line: r.Line, What: "the replace directive to " + r.New, Msg: "the directory " + to + " has no go.mod among the files the preparation reads"}
		}
	}
	return reqs, repls, nil
}

// goEffective is the module a requirement is taken from: its replacement (one for its exact version before one for
// every version) or itself; local says that the replacement is a directory of the repository.
func goEffective(q GoReq, repls []GoReplace) (mod, version string, local bool) {
	found := -1
	for i, r := range repls {
		if r.Old == q.Path && (r.OldVersion == q.Version || r.OldVersion == "" && (found < 0 || repls[found].OldVersion == "")) {
			found = i
		}
	}
	if found < 0 {
		return q.Path, q.Version, false
	}
	r := repls[found]
	return r.New, r.NewVersion, goDirPath(r.New)
}

// GoSumCheck refuses a requirement whose module (the replacement's, when replaced) lacks its hash or its go.mod hash in
// sums: go.sum is the lock, and a download that has to add a line is a download nothing checks. The first requirement
// in file order is named, with the line of its require directive.
func GoSumCheck(reqs []GoReq, repls []GoReplace, sums map[string]string) error {
	for _, q := range reqs {
		mod, v, local := goEffective(q, repls)
		for _, k := range []string{mod + " " + v, mod + " " + v + goModSuffix} {
			if _, ok := sums[k]; !ok && !local {
				return &LockError{Line: q.Line, What: "the go.sum line " + k, Msg: "the go.sum has no line for " + k + ", and a download would add it without a check: run go mod tidy in the project"}
			}
		}
	}
	return nil
}
