package prep

import (
	"regexp"
	"strings"
)

// GoReq is one requirement of a go.mod and GoReplace one replace directive of it; Line is the 1-based line of each.
type GoReq struct {
	Path, Version string
	Line          int
}

// GoReplace is old [oldversion] => new [newversion]; a new that is a directory path has no version.
type GoReplace struct {
	Old, OldVersion, New, NewVersion string
	Line                             int
}

var (
	// goVersionForm is the canonical form only (semver.Canonical, or that and +incompatible): go reads any other form
	// through a query of the network, so a version that is not canonical is refused where it is read.
	goVersionForm = goVersionCheck{regexp.MustCompile("^v(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)" +
		"(-(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)([.](0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*)?([+]incompatible)?$")}
	goVerbs = map[string]bool{"module": true, "go": true, "toolchain": true, "godebug": true, "require": true, "exclude": true,
		"replace": true, "retract": true, "tool": true, "ignore": true}
)

// goVersionCheck is goVersionForm plus the one rewrite go makes before it checks a version: in a gopkg.in path it drops
// everything up to and including "-gopkgin-" and then looks the rest up, so a version that holds that word is refused.
type goVersionCheck struct{ form *regexp.Regexp }

func (c goVersionCheck) MatchString(v string) bool {
	return c.form.MatchString(v) && !strings.Contains(v, "-gopkgin-")
}

// goDirPath is the form that makes a replacement a directory: ., .., ./x, ../x or /x.
func goDirPath(p string) bool {
	return p == "." || p == ".." || strings.HasPrefix(p, "./") || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/")
}

// goTokens splits a go.mod line into its words: a quoted word (double quote or the raw quote) is one word without
// escapes, "=>" is a word of its own, and // starts a comment outside quotes. The second result is a refusal text.
func goTokens(l string) ([]string, string) {
	var out []string
	for i := 0; i < len(l); {
		c := l[i]
		switch {
		case c == ' ' || c == 9 || c == 13:
			i++
		case strings.HasPrefix(l[i:], "//"):
			return out, ""
		case strings.HasPrefix(l[i:], "=>"):
			out, i = append(out, "=>"), i+2
		case c == 34 || c == 96:
			j := strings.IndexByte(l[i+1:], c)
			if j < 0 {
				return nil, "a quoted word is not closed"
			}
			if c == 34 && strings.IndexByte(l[i+1:i+1+j], 92) >= 0 {
				return nil, "a quoted word holds an escape, which the preparation does not read"
			}
			out, i = append(out, l[i+1:i+1+j]), i+j+2
		default:
			j := i
			for j < len(l) && !strings.ContainsRune(" "+string(rune(9))+string(rune(13))+string(rune(34)), rune(l[j])) &&
				!strings.HasPrefix(l[j:], "//") && !strings.HasPrefix(l[j:], "=>") {
				j++
			}
			out, i = append(out, l[i:j]), j
		}
	}
	return out, ""
}
