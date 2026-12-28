package toolchain

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var digestForm = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// row reads one policy row.
func (p *Policy) row(f []string) error {
	n := map[string]int{"revision": 2, "pinned": 2, "image": 5, "default": 3, "tool": 3, "pin": 4, "deny": 2}[f[0]]
	switch {
	case n == 0:
		return errors.New("unknown row " + f[0])
	case len(f) != n:
		return errors.New(f[0] + " takes " + strconv.Itoa(n-1) + " fields")
	case f[0] == "revision" && p.Revision == "":
		p.Revision = f[1]
	case f[0] == "pinned" && (f[1] == "on" || f[1] == "off"):
		p.Pinned = f[1] == "on"
	case f[0] == "image":
		return p.image(f[1], strings.Split(f[2], ","), f[3], f[4])
	case f[0] == "default" && p.defaults[f[1]] == "":
		p.defaults[f[1]] = f[2]
	case f[0] == "tool" && (f[1] == "maven" || f[1] == "gradle") && toolForm.MatchString(f[2]) && p.Tools[f[1]] == "":
		p.Tools[f[1]] = f[2]
	case f[0] == "pin" && digestForm.MatchString(f[3]) && p.pins[[2]string{f[1], f[2]}] == "":
		p.pins[[2]string{f[1], f[2]}] = f[3]
	case f[0] == "deny" && digestForm.MatchString(f[1]):
		p.denies = append(p.denies, f[1])
	default:
		return errors.New("a " + f[0] + " row that is repeated or holds a value it does not take")
	}
	return nil
}
