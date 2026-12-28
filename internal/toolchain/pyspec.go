package toolchain

import (
	"cmp"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var pyClause = regexp.MustCompile("^(>=|<=|==|!=|~=|[<>=~^])? *([0-9]+)(?:[.]([0-9]+|[*]))?(?:[.]([0-9]+|[*]))?$")

// admits reports whether Python x.y, at its newest patch, satisfies spec: a version (3.12, 3.12.4), PEP 440 clauses
// joined by commas (>=, >, <=, <, ==, !=, ~=, .* wildcards) or Poetry's ^ and ~, and alternatives joined by ||.
func admits(spec string, x, y int) (bool, error) {
	if strings.TrimSpace(spec) == "*" {
		return true, nil
	}
	for _, alt := range strings.Split(spec, "||") {
		all := true
		for _, cl := range strings.Split(alt, ",") {
			m := pyClause.FindStringSubmatch(strings.TrimSpace(cl))
			if m == nil {
				return false, errors.New(strings.TrimSpace(cl) + " is not a Python version or specifier Underswell reads")
			}
			a, _ := strconv.Atoi(m[2])
			c := cmp.Compare(x, a)
			if b, err := strconv.Atoi(m[3]); err == nil && c == 0 {
				c = cmp.Compare(y, b)
			}
			patch, wild := m[4] != "" && m[4] != "*", m[3] == "*" || m[4] == "*"
			switch m[1] {
			case ">=", ">":
				all = all && c >= 0
			case "<", "<=":
				all = all && c < 0
			case "!=":
				all = all && (c != 0 || !wild)
			case "~=", "^":
				all = all && c >= 0 && x == a && (m[1] == "^" || !patch || c == 0)
			default:
				all = all && c == 0
			}
		}
		if all {
			return true, nil
		}
	}
	return false, nil
}
