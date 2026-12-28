package prep

import (
	"errors"
	"strings"
)

// compareMarker applies a marker operator to two values; isVersion says that one of them is a version variable.
func compareMarker(op, l, r string, isVersion bool) (bool, error) {
	var ok bool
	var err error
	switch op {
	case "in":
		ok = strings.Contains(r, l)
	case "not in":
		ok = !strings.Contains(r, l)
	case "===":
		ok = l == r
	case "==", "!=", "<", "<=", ">", ">=", "~=":
		if isVersion {
			ok, err = compareVersions(op, l, r)
		} else if op == "==" || op == "!=" {
			ok = (l == r) == (op == "==")
		} else {
			err = errors.New("the operator " + op + " compares versions, and " + quoted(l) + " and " + quoted(r) + " are not")
		}
	default:
		err = errors.New("the marker has an operator " + quoted(op) + " it does not know")
	}
	return ok, err
}
