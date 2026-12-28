package evidence

import (
	"errors"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The dependency-lock entry of a dependency change (slice 5), written by the engine after it regenerated the lock of an
// attempt's manifests: manifests (paths, blob ids), lock (path, blob id, sha256), recipe, run, denied hosts, notices.
// Names and ids only, never a credential.
const (
	KindDependencyLock    = "dependency-lock"
	SubjectDependencyLock = "deps/lock"
	// DependencyLockPath is the one lock file a dependency change writes (npm only).
	DependencyLockPath = "package-lock.json"
	manifestFile       = "package.json"
)

// DependencyLock is the entry's payload.
type DependencyLock struct {
	Manifests, ManifestBlobs                      []string
	LockPath, LockBlob, LockSHA256, Recipe, RunID string
	Denied                                        map[string]int
	Notices                                       []string
}

func (l *DependencyLock) pairs() ([]string, []any) {
	return []string{"manifests", "manifest_blobs", "lock_path", "lock_blob", "lock_sha256", "recipe", "run_id", "denied", "notices"},
		[]any{&l.Manifests, &l.ManifestBlobs, &l.LockPath, &l.LockBlob, &l.LockSHA256, &l.Recipe, &l.RunID, &l.Denied, &l.Notices}
}

// unplain reports whether a string of the entry would not survive the JSON codec or a database: invalid UTF-8, U+FFFD (the
// codec's mark for a bad byte), or a NUL.
func (l DependencyLock) unplain() bool {
	all := slices.Concat(l.Manifests, l.ManifestBlobs, l.Notices, []string{l.LockPath, l.LockBlob, l.LockSHA256, l.Recipe, l.RunID})
	for host := range l.Denied {
		all = append(all, host)
	}
	return slices.ContainsFunc(all, func(s string) bool { return strings.ContainsRune(s, utf8.RuneError) || strings.ContainsRune(s, 0) })
}

// Payload is the entry's JSON payload; it refuses a string that is unplain.
func (l DependencyLock) Payload() ([]byte, error) {
	if l.unplain() {
		return nil, errors.New("the dependency-lock entry holds text that is not plain valid Unicode")
	}
	return encode(l.pairs())
}

// ManifestPathOK reports whether p is a manifest path of a dependency change: a clean relative path of at most 256 bytes, valid
// UTF-8 of graphic runes only (no control, format, line or paragraph separator or private-use rune, no U+FFFD; a space separator
// such as U+00A0 is graphic and taken), with no node_modules directory, whose last element is package.json.
func ManifestPathOK(p string) bool {
	if p == "" || len(p) > 256 || path.IsAbs(p) || path.Clean(p) != p || path.Base(p) != manifestFile || strings.HasPrefix(p, "../") {
		return false
	}
	for _, e := range strings.Split(p, "/") {
		if e == "node_modules" {
			return false
		}
	}
	return !strings.ContainsFunc(p, func(r rune) bool { return r == utf8.RuneError || !unicode.IsGraphic(r) })
}
