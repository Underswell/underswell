package prep

import "strings"

// ParseGoMod reads the requirements and the replace directives of a go.mod by the grammar of the file: one directive
// to a line or a block verb ( ... ), words separated by blanks, quotes and // comments. A directive that is no go.mod
// directive, a block that is not closed, a requirement that is not a module path and a version, a replacement that is
// not old => new in one of its two forms, and a control character are refused by line (a LockError), so that nothing
// reaches the download that the preparation did not read.
func ParseGoMod(src string) ([]GoReq, []GoReplace, error) {
	var reqs []GoReq
	var repls []GoReplace
	block, opened := "", 0
	bad := func(i int, what, msg string) error { return &LockError{Line: i + 1, What: what, Msg: msg} }
	for i, l := range strings.Split(src, nl) {
		if strings.IndexFunc(l, func(r rune) bool { return r < 32 && r != 9 && r != 13 || r == 127 }) >= 0 {
			return nil, nil, bad(i, "a control character in go.mod", "a go.mod holds no control character")
		}
		w, why := goTokens(l)
		if why != "" {
			return nil, nil, bad(i, "a line of go.mod", why)
		}
		verb, args := "", w
		switch {
		case len(w) == 0:
			continue
		case block != "" && len(w) == 1 && w[0] == ")":
			block = ""
			continue
		case block != "":
			verb = block
		case len(w) == 1 && w[0] == ")":
			return nil, nil, bad(i, "a line of go.mod", "a closing parenthesis outside a block")
		case !goVerbs[w[0]]:
			return nil, nil, bad(i, "the directive "+w[0], "it is no go.mod directive")
		case w[len(w)-1] == "(":
			if len(w) != 2 {
				return nil, nil, bad(i, "a line of go.mod", "a block opens with its directive and a parenthesis only")
			}
			block, opened = w[0], i
			continue
		default:
			verb, args = w[0], w[1:]
		}
		var err error
		switch verb {
		case "require":
			reqs, err = goRequire(reqs, args, i)
		case "replace":
			repls, err = goReplaceOf(repls, args, i)
		default:
			err = goOther(verb, args, i)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	if block != "" {
		return nil, nil, bad(opened, "the block "+block, "it is not closed")
	}
	return reqs, repls, nil
}
