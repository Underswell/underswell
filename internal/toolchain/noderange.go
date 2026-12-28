package toolchain

import (
	"strconv"
	"strings"
)

// comparator is one npm range word read by major: >=, >, <=, <, ^, ~, = or a bare version, X, X.Y, X.x or *.
func comparator(c string, major int) (bool, error) {
	op := c[:len(c)-len(strings.TrimLeft(c, "<>=^~"))]
	rest := strings.TrimPrefix(c[len(op):], "v")
	if rest == "" || rest == "*" || rest == "x" {
		return op == "", nil
	}
	n, err := strconv.Atoi(strings.SplitN(rest, ".", 2)[0])
	if err != nil || strings.Contains(c, "-") {
		return false, &rangeError{c}
	}
	tail := strings.Contains(rest, ".") && strings.Trim(strings.SplitN(rest, ".", 2)[1], "0.x") != ""
	switch op {
	case ">=":
		return major >= n, nil
	case ">":
		return major > n || major == n && strings.Contains(rest, "."), nil
	case "<=":
		return major <= n, nil
	case "<":
		return major < n || major == n && tail, nil
	case "", "=", "^", "~":
		return major == n, nil
	}
	return false, &rangeError{c}
}

type rangeError struct{ word string }

func (e *rangeError) Error() string {
	return "the range word " + e.word + " is not read: write the range with >=, <, ^, ~ or X.x words"
}
