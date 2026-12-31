// Package newer looks once a day for a newer public release.
package newer

import (
	"slices"
	"strconv"
	"strings"
)

// release is the version that runs; the release build links it in. Empty: a development build.
var release string

const tags = "https://github.com/Underswell/underswell/releases/tag/"

// numbers reads vMAJOR.MINOR.PATCH.
func numbers(v string) ([]int, bool) {
	rest, ok := strings.CutPrefix(v, "v")
	parts := strings.Split(rest, ".")
	if !ok || len(parts) != 3 {
		return nil, false
	}
	var n []int
	for _, p := range parts {
		i, err := strconv.Atoi(p)
		if err != nil || i < 0 || strconv.Itoa(i) != p {
			return nil, false
		}
		n = append(n, i)
	}
	return n, true
}

// notice is what to say when location names a release newer than running, else nil. The running
// version's suffix does not count: v0.58.1-dt is as new as v0.58.1.
func notice(running, location, get string) map[string]string {
	next, ok := strings.CutPrefix(location, tags)
	base, _, _ := strings.Cut(running, "-")
	there, thereOK := numbers(next)
	here, hereOK := numbers(base)
	if !ok || !thereOK || !hereOK || slices.Compare(there, here) <= 0 {
		return nil
	}
	return map[string]string{"now": running, "next": next, "notes": location, "get": get}
}
