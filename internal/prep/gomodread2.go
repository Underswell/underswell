package prep

import "slices"

// goRequire adds the requirement a require directive names: a module path and a version, nothing else.
func goRequire(reqs []GoReq, args []string, i int) ([]GoReq, error) {
	if len(args) != 2 || !goPathOK(args[0]) || !goVersionForm.MatchString(args[1]) {
		return reqs, &LockError{Line: i + 1, What: "a require directive", Msg: "a requirement is a module path and a version such as v1.2.3"}
	}
	return append(reqs, GoReq{args[0], args[1], i + 1}), nil
}

// goReplaceOf adds the replacement a replace directive names. The left side is a module path and optionally a
// version. The right side is a directory path alone, or a module path with a version.
func goReplaceOf(repls []GoReplace, args []string, i int) ([]GoReplace, error) {
	bad := func(msg string) ([]GoReplace, error) {
		return repls, &LockError{Line: i + 1, What: "a replace directive", Msg: msg}
	}
	at := slices.Index(args, "=>")
	if at < 1 || at > 2 || slices.Index(args[at+1:], "=>") >= 0 || len(args)-at-1 < 1 || len(args)-at-1 > 2 {
		return bad("a replacement is old [version] => new [version]")
	}
	left, right := args[:at], args[at+1:]
	r := GoReplace{Old: left[0], New: right[0], Line: i + 1}
	if len(left) == 2 {
		r.OldVersion = left[1]
	}
	if len(right) == 2 {
		r.NewVersion = right[1]
	}
	switch {
	case !goPathOK(r.Old) || len(left) == 2 && !goVersionForm.MatchString(r.OldVersion):
		return bad("the replaced module is a module path with an optional version such as v1.2.3")
	case goDirPath(r.New) && len(right) == 1:
		for _, c := range []byte(r.New) {
			if c <= 32 || c >= 127 || c == 92 {
				return bad("the replacement directory holds a character the preparation does not read")
			}
		}
	case goDirPath(r.New) || !goPathOK(r.New) || !goVersionForm.MatchString(r.NewVersion):
		return bad("a replacement is a directory path alone, or a module path with a version such as v1.2.3")
	}
	return append(repls, r), nil
}
