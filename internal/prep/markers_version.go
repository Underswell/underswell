package prep

import (
	"errors"
	"strconv"
	"strings"
)

// version is a plain release: its numeric segments, and whether it ended in .* (a prefix match).
type version struct {
	n    []int
	star bool
}

func (v version) String() string {
	var s []string
	for _, n := range v.n {
		s = append(s, strconv.Itoa(n))
	}
	return strings.Join(s, ".")
}

// release reads 1, 3.12 or 3.12.4, and with wild also 3.* ; anything else (a suffix, a pre-release) is not plain.
func release(s string, wild bool) (version, bool) {
	var v version
	parts := strings.Split(strings.TrimSpace(s), ".")
	for i, p := range parts {
		if wild && p == "*" && i == len(parts)-1 && i > 0 {
			v.star = true
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p != strconv.Itoa(n) {
			return version{}, false
		}
		v.n = append(v.n, n)
	}
	return v, len(v.n) > 0
}

func cmpRelease(a, b []int) int {
	for i := 0; i < max(len(a), len(b)); i++ {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x - y
		}
	}
	return 0
}

// compareVersions applies a PEP 440 operator to two plain releases.
func compareVersions(op, l, r string) (bool, error) {
	a, okA := release(l, false)
	b, okB := release(r, true)
	if !okA || !okB {
		return false, errors.New("the versions " + quoted(l) + " " + op + " " + quoted(r) + " are not plain releases")
	}
	c := cmpRelease(a.n, b.n)
	if b.star {
		if op != "==" && op != "!=" {
			return false, errors.New("a wildcard version needs == or !=")
		}
		pre := cmpRelease(padTo(a.n, len(b.n)), b.n) == 0
		return pre == (op == "=="), nil
	}
	switch op {
	case "==":
		return c == 0, nil
	case "!=":
		return c != 0, nil
	case "<":
		return c < 0, nil
	case "<=":
		return c <= 0, nil
	case ">":
		return c > 0, nil
	case ">=":
		return c >= 0, nil
	case "~=":
		if len(b.n) < 2 {
			return false, errors.New("~= needs a release of two segments or more")
		}
		k := len(b.n) - 1
		return c >= 0 && cmpRelease(padTo(a.n, k), b.n[:k]) == 0, nil
	}
	return false, errors.New("the operator " + op + " does not compare versions")
}

func padTo(n []int, k int) []int {
	for len(n) < k {
		n = append(n, 0)
	}
	return n[:k]
}
