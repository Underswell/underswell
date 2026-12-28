package toolchain

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	goLine      = regexp.MustCompile("^(go|toolchain)[ ]+(?:go)?([0-9]+[.][0-9]+(?:[.][0-9]+)?(?:rc[0-9]+|beta[0-9]+)?)$")
	goRelease   = regexp.MustCompile("^([0-9]+[.][0-9]+)(?:[.][0-9]+)?$")
	goReplaceTo = regexp.MustCompile("=>[ ]*([^ ]+)")
)

// ReadGo gives the Go versions a go.mod declares: the go line and the toolchain line (What go and toolchain). A
// replace directive that points to a directory outside the repository (from the go.mod's own directory: ../x at the root, ../../x
// below it, or /x) is refused: the preparation has no
// such module, and the sandbox none either. Prerelease versions are refused by GoVersion.
func ReadGo(file string, data []byte) ([]Declared, error) {
	var out []Declared
	block := false
	for i, l := range strings.Split(string(data), nl) {
		if j := strings.Index(l, "//"); j >= 0 {
			l = l[:j]
		}
		l = strings.TrimSpace(l)
		switch {
		case l == "replace (":
			block = true
		case block && l == ")":
			block = false
		case block || strings.HasPrefix(l, "replace "):
			if m := goReplaceTo.FindStringSubmatch(l); m != nil && goOutside(file, strings.Trim(m[1], string([]byte{34, 96}))) {
				return nil, &Refusal{"the replace directive to " + m[1], file, i + 1, "it names a directory outside the repository, which the preparation and the sandbox do not have"}
			}
		default:
			if m := goLine.FindStringSubmatch(l); m != nil {
				out = append(out, Declared{"go", m[1], m[2], file, i + 1})
			}
		}
	}
	return out, nil
}

// goOutside says that a replacement directory, taken from the directory of the go.mod that names it (file, a slash path of
// the repository), is absolute or leaves the repository: a go.mod below the root may go up to a directory that is still in it.
func goOutside(file, to string) bool {
	if strings.HasPrefix(to, "/") {
		return true
	}
	if to != "." && to != ".." && !strings.HasPrefix(to, "./") && !strings.HasPrefix(to, "../") {
		return false
	}
	up := path.Join(path.Dir(file), to)
	return up == ".." || strings.HasPrefix(up, "../")
}

// GoVersion is the Go X.Y a project needs: at least the highest of its go and toolchain lines, taken at the minor
// (GOTOOLCHAIN stays local, so the image's Go must not be below it). From is that declaration. A prerelease is
// refused, and so is a need above the highest minor the policy allows.
func GoVersion(ds []Declared, allowed []string) (Need, error) {
	var need Need
	for _, d := range ds {
		if d.Ecosystem != "go" {
			continue
		}
		m := goRelease.FindStringSubmatch(d.Value)
		if m == nil {
			return Need{}, &Refusal{"the Go " + d.Value, d.File, d.Line, "a prerelease Go is not allowed"}
		}
		if need.Version == "" || compareVersions(m[1], need.Version) > 0 {
			need = Need{"go", "go", m[1], false, d}
		}
	}
	if need.Version != "" && !slices.ContainsFunc(allowed, func(a string) bool { return compareVersions(a, need.Version) >= 0 }) {
		return Need{}, &Refusal{"the Go " + need.Version, need.From.File, need.From.Line, "the toolchain policy allows go " + strings.Join(allowed, ", ") + ", none is high enough"}
	}
	return need, nil
}
