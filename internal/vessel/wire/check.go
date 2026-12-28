package wire

import (
	"path"
	"regexp"
	"strings"
)

var (
	uuidRE    = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
	hex64RE   = regexp.MustCompile("^[0-9a-f]{64}$")
	commitRE  = regexp.MustCompile("^[0-9a-f]{40}$")
	envKeyRE  = regexp.MustCompile("^[A-Z_][A-Z0-9_]*$")
	nameRE    = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")
	reserved  = []string{"PATH", "HOME", "LANG", "TMPDIR", "UW_EXECUTION_ID"}
	toolRE    = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$")
	osArchRE  = regexp.MustCompile("^[a-z0-9]{1,16}$")
	productRE = regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$")
)

// IsUUID reports a lower-case UUID text.
func IsUUID(s string) bool { return uuidRE.MatchString(s) }

// IsSHA256 reports 64 lower-case hex digits.
func IsSHA256(s string) bool { return hex64RE.MatchString(s) }

// IsContentDigest reports "sha256:" and 64 lower-case hex digits.
func IsContentDigest(s string) bool {
	h, ok := strings.CutPrefix(s, "sha256:")
	return ok && IsSHA256(h)
}

// IsCommit reports a full commit id.
func IsCommit(s string) bool { return commitRE.MatchString(s) }

// IsName reports an input name: a plain file name, no slash.
func IsName(s string) bool { return nameRE.MatchString(s) && s != "." && s != ".." }

// RelPath reports a clean relative path inside the workspace: not absolute, no "..", no ".".
func RelPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || path.Clean(p) != p || p == "." {
		return false
	}
	for _, e := range strings.Split(p, "/") {
		if e == ".." {
			return false
		}
	}
	return true
}

// ReservedEnv reports a variable the runner sets itself, which a job may not set.
func ReservedEnv(k string) bool {
	for _, r := range reserved {
		if k == r {
			return true
		}
	}
	return false
}
