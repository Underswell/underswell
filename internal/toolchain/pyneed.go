package toolchain

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var pyMinor = regexp.MustCompile("^([0-9]+)[.]([0-9]+)$")

// Python is the Python X.Y a project needs: the highest minor of allowed (the policy's, each X.Y) that every declared
// version and specifier admits; From is the first declaration. An unreadable declaration, or no allowed minor that
// fits, is refused.
func Python(ds []Declared, allowed []string) (Need, error) {
	var declared []Declared
	for _, d := range ds {
		if d.Ecosystem == "python" {
			declared = append(declared, d)
		}
	}
	if len(declared) == 0 {
		return Need{}, nil
	}
	need, bx, by := Need{}, -1, -1
	for _, minor := range allowed {
		m := pyMinor.FindStringSubmatch(minor)
		if m == nil {
			return Need{}, errors.New("the policy's Python " + minor + " is not X.Y")
		}
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		fits := true
		for _, d := range declared {
			ok, err := admits(d.Value, x, y)
			if err != nil {
				return Need{}, &Refusal{"the Python " + d.Value, d.File, d.Line, err.Error()}
			}
			fits = fits && ok
		}
		if fits && (x > bx || x == bx && y > by) {
			need, bx, by = Need{"python", "python", minor, false, declared[0]}, x, y
		}
	}
	if need.Version == "" {
		d := declared[0]
		return Need{}, &Refusal{"the Python " + d.Value, d.File, d.Line, "no Python the policy allows (" + strings.Join(allowed, ", ") + ") satisfies every declared version"}
	}
	return need, nil
}
