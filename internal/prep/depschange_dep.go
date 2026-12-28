package prep

import (
	"regexp"
	"strconv"

	"underswell/internal/toolchain"
)

// semver identifiers: a numeric prerelease identifier has no leading zero (SemVer 9); build identifiers are free.
const preID = "(0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)"

// exactSpec is a semver version with no range, prefix, tag or source: major.minor.patch, then an optional prerelease and build.
var exactSpec = regexp.MustCompile("^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)(-" + preID + "([.]" + preID + ")*)?([+][0-9A-Za-z-]+([.][0-9A-Za-z-]+)*)?$")

// exactVersion is npm's own rule for a version: at most 256 bytes (semver's MAX_LENGTH) and each of major, minor and patch at most
// 9007199254740991 (Number.MAX_SAFE_INTEGER); a larger one is a tag to npm; and npm must class it as a registry spec, which a text
// ending in .tgz, .tar.gz or .tar (any case; for npm 10 also tar, any character, gz) is not, for either npm. Stricter than npm: a numeric prerelease identifier with a leading zero
// (SemVer 9), and every spelling but major.minor.patch (npm also reads v1.2.3, =1.2.3 and padded versions).
func exactVersion(s string) bool {
	m := exactSpec.FindStringSubmatch(s)
	if len(s) > 256 || m == nil || specClass(s) != "registry" {
		return false
	}
	for _, c := range m[1:4] {
		if n, err := strconv.ParseUint(c, 10, 64); err != nil || n > 9007199254740991 {
			return false
		}
	}
	return true
}

// compareDep judges one dependency of the tables x and y (before and after): a spec whose decoded value is the same is left
// as it is, whatever it is, and so is a removal; an added or changed one must be an exact version of a name npm still accepts: a
// valid new name for a package that was in neither table before (known is false), a valid old name for one that was.
func compareDep(sec, name string, x, y map[string]any, known bool) (DepChange, bool, error) {
	old, hadOld := x[name]
	now, hasNow := y[name]
	if hadOld == hasNow && same(old, now, false) {
		return DepChange{}, false, nil
	}
	c := DepChange{sec, name, specText(old, hadOld), specText(now, hasNow), !hadOld, !hasNow}
	s, isStr := now.(string)
	switch {
	case !hasNow:
	case known && !oldName(name) || !known && !newName(name):
		return c, true, &DepsRefusal{"name", name, "it is no package name"}
	case !isStr || !exactVersion(s):
		return c, true, &DepsRefusal{"spec", name, "the spec " + strconv.Quote(clip(toolchain.PlainSpec(c.New, name))) + " is no exact registry version (a range, tag, alias, git, file or URL source is refused)"}
	}
	return c, true, nil
}
