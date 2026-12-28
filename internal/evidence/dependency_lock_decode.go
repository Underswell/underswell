package evidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

var (
	gitObjectID = regexp.MustCompile("^[0-9a-f]{40}$")
	sha256Hex   = regexp.MustCompile("^[0-9a-f]{64}$")
)

// DecodeDependencyLock decodes a payload of exactly the nine keys, each once, and nothing after it: at least one manifest path
// (a clean package.json path, no two alike) with one blob id each, the lock path package-lock.json, a lock blob id and a lock
// sha256 well formed, a recipe and a run id present, each denied host counted at least once.
func DecodeDependencyLock(payload []byte) (DependencyLock, error) {
	var l DependencyLock
	fail := func(why string) (DependencyLock, error) {
		return DependencyLock{}, errors.New("the dependency-lock payload " + why)
	}
	got, err := topKeys(payload)
	if err != nil {
		return fail("is refused: " + err.Error())
	}
	keys, fields := l.pairs()
	if err := checkKeys(got, keys); err != nil {
		return fail(err.Error())
	}
	var m map[string]json.RawMessage
	if err := json.NewDecoder(bytes.NewReader(payload)).Decode(&m); err != nil {
		return fail("is refused: it is not one JSON object")
	}
	for i, k := range keys {
		if hasNull(m[k]) {
			return fail("has a null in the list " + k)
		}
		if err := json.Unmarshal(m[k], fields[i]); err != nil {
			return fail("holds a bad " + k)
		}
	}
	if l.unplain() {
		return fail("holds text that is not plain valid Unicode")
	}
	if why := l.problem(); why != "" {
		return fail("holds " + why)
	}
	return l, nil
}

// blank reports whether s is empty or only white space.
func blank(s string) bool { return strings.TrimSpace(s) == "" }

// problem names the first thing wrong with a decoded entry, or is "".
func (l DependencyLock) problem() string {
	switch {
	case len(l.Manifests) == 0:
		return "no manifest"
	case len(l.ManifestBlobs) != len(l.Manifests):
		return "not one blob id per manifest"
	case l.LockPath != DependencyLockPath:
		return "a lock path other than " + DependencyLockPath
	case !gitObjectID.MatchString(l.LockBlob) || !sha256Hex.MatchString(l.LockSHA256):
		return "a malformed lock blob id or lock sha256"
	case blank(l.Recipe) || blank(l.RunID):
		return "no recipe or run id"
	}
	for i, p := range l.Manifests {
		if !ManifestPathOK(p) || slices.Contains(l.Manifests[:i], p) {
			return "a manifest path that is no clean package.json path, or a repeated one: " + show(p)
		}
		if !gitObjectID.MatchString(l.ManifestBlobs[i]) {
			return "a malformed manifest blob id for " + show(p)
		}
	}
	for host, n := range l.Denied {
		if blank(host) || n < 1 {
			return "a denied host that is unnamed or counted less than once"
		}
	}
	return ""
}
