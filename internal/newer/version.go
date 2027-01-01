// Package newer looks once a day for a newer public release.
package newer

import (
	"slices"
	"strconv"
	"strings"
)

// release is the version that runs; the release build links it in. Empty: a development build.
var release string

// Releases is the public releases' address; the look and underswell upgrade ask it.
const Releases = "https://github.com/Underswell/underswell/releases"

const tags = Releases + "/tag/"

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

// Published is the version that location, a release's page, names. A suffix is none.
func Published(location string) (string, bool) {
	v, ok := strings.CutPrefix(location, tags)
	if _, is := numbers(v); !ok || !is {
		return "", false
	}
	return v, true
}

// Later says whether next is a release newer than running. The running version's suffix does not
// count: v0.58.1-dt is as new as v0.58.1.
func Later(running, next string) bool {
	base, _, _ := strings.Cut(running, "-")
	there, thereOK := numbers(next)
	here, hereOK := numbers(base)
	return thereOK && hereOK && slices.Compare(there, here) > 0
}

// notice is what to say when location names a release newer than running, else nil. "one" tells the
// page that this installation's command finds and fetches the release by itself.
func notice(running, location, get string) map[string]string {
	next, ok := Published(location)
	if !ok || !Later(running, next) {
		return nil
	}
	return map[string]string{"now": running, "next": next, "notes": location, "get": get, "one": "underswell upgrade"}
}
