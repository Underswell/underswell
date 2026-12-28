package toolchain

import (
	"encoding/base64"
	"slices"
	"strings"
)

// nodeLockHosts are the registries a lock file may name, those the preparation's proxy lets each package manager reach.
var nodeLockHosts = map[string][]string{"npm": {"registry.npmjs.org"}, "pnpm": {"registry.npmjs.org"},
	"yarn": {"registry.npmjs.org", "registry.yarnpkg.com"}, "yarn-berry": {"registry.npmjs.org", "registry.yarnpkg.com"}}

// lockDigests are the byte lengths of the digests of the SRI algorithms a lock may use.
var lockDigests = map[string]int{"sha1": 20, "sha256": 32, "sha384": 48, "sha512": 64}

// lockSum reports whether v is one or more SRI hashes, as npm and pnpm write them: each an algorithm and a padded base64
// digest of that algorithm's length, so that a spelled-out name with a short or garbled digest is no hash.
func lockSum(v string) bool {
	for _, f := range strings.Split(v, " ") {
		algo, digest, ok := strings.Cut(f, "-")
		raw, err := base64.StdEncoding.DecodeString(digest)
		if n, known := lockDigests[algo]; !ok || !known || err != nil || len(raw) != n {
			return false
		}
	}
	return true
}

// lockCheck keeps the refusal of a lock file that stands first by line.
type lockCheck struct {
	tool, file string
	bad        *Refusal
}

func (c *lockCheck) fail(line int, what, why string) {
	if c.bad == nil || line < c.bad.Line {
		c.bad = &Refusal{what, c.file, line, why}
	}
}

func (c *lockCheck) err() error {
	if c.bad == nil {
		return nil
	}
	return c.bad
}

// url refuses a source that is no https URL of a registry the install reaches.
func (c *lockCheck) url(line int, u string) {
	rest, ok := strings.CutPrefix(u, "https://")
	host, _, _ := strings.Cut(rest, "/")
	hosts := strings.Join(nodeLockHosts[c.tool], " and ")
	shown := CutSource(u)
	at, _, _ := strings.Cut(strings.TrimPrefix(shown, "https://"), "/")
	switch {
	case !ok:
		c.fail(line, "the source "+shown, "it is not an https URL: the install reaches "+hosts+" only")
	case !slices.Contains(nodeLockHosts[c.tool], host):
		c.fail(line, "the source "+shown, "its host "+at+" is not a registry the install reaches: "+hosts)
	}
}

// integrity refuses a package without a valid integrity hash (lockSum).
func (c *lockCheck) integrity(line int, what, v string) {
	if !lockSum(v) {
		c.fail(line, what, "it has no valid integrity hash: regenerate the lock file with the package manager")
	}
}
