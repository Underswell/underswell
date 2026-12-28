package prep

import (
	"strconv"
)

// MaxManifestBytes is the largest package.json a dependency change reads.
const MaxManifestBytes = 1 << 20

// depsSections are the only tables of a package.json a dependency change may touch.
var depsSections = []string{"dependencies", "devDependencies"}

// DepsFiles are the two files of a project's root as one tree has them: package.json, and package-lock.json when HasLock.
type DepsFiles struct {
	Manifest, Lock []byte
	HasLock        bool
}

// DepChange is one dependency whose spec differs. Old is "" and Added is true for an added one, New is "" and Removed is true for a
// removed one; an existing empty spec (Old "" with Added false) is therefore a replacement, never an addition.
type DepChange struct {
	Section, Name, Old, New string
	Added, Removed          bool
}

// DepsRefusal is a refusal of a dependency change. Code is one of too-large, invalid, duplicate, other-key, table, name, spec, both,
// lock, none: the closed list. Name is the key or dependency at fault, when there is one.
type DepsRefusal struct{ Code, Name, Why string }

func (e *DepsRefusal) Error() string {
	n := ""
	if e.Name != "" {
		n = " " + strconv.Quote(clip(e.Name))
	}
	return "prep: dependency change refused (" + e.Code + ")" + n + ": " + e.Why
}

// clip is s cut to 80 bytes, so that a refusal never repeats a large value of the agent's file.
func clip(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}
