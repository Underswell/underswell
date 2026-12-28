package prep

import (
	"regexp"
	"strings"
)

// goSumHash is the one form of hash a go.sum is read for: h1: and 32 bytes in base64.
var goSumHash = regexp.MustCompile("^h1:[A-Za-z0-9+/]{43}=$")

// goModSuffix marks the line of a go.sum that holds the hash of a module's go.mod alone.
const goModSuffix = "/go.mod"

// ParseGoSum reads a go.sum: lines of a module path, a version (with /go.mod for the go.mod hash alone) and an h1 hash,
// blank lines skipped. It gives the hash of each "path version" key. A line of another shape, a path or version that is
// no module path or version, a hash of another form and two different hashes for one key are refused by line (a
// LockError): the lock is read before any download, never taken as it is.
func ParseGoSum(src string) (map[string]string, error) {
	sums := map[string]string{}
	for i, l := range strings.Split(src, nl) {
		f := strings.Fields(l)
		bad := func(what, msg string) error { return &LockError{Line: i + 1, What: what, Msg: msg} }
		switch {
		case len(f) == 0:
			continue
		case len(f) != 3:
			return nil, bad("a line of go.sum", "a go.sum line is a module path, a version and a hash")
		case !goPathOK(f[0]) || !goVersionForm.MatchString(strings.TrimSuffix(f[1], goModSuffix)):
			return nil, bad("a line of go.sum", "the module path or the version of the line has a form the preparation does not read")
		case !goSumHash.MatchString(f[2]):
			return nil, bad("the hash of "+f[0]+" "+f[1], "a go.sum hash is h1: and 32 bytes in base64")
		}
		key := f[0] + " " + f[1]
		if old, ok := sums[key]; ok && old != f[2] {
			return nil, bad("the hash of "+key, "the go.sum names two different hashes for it")
		}
		sums[key] = f[2]
	}
	return sums, nil
}
