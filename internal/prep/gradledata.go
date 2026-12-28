package prep

import (
	"path"
	"slices"
	"strings"
)

// The bounds of the data files a Gradle preparation adds to its build files: their number, the bytes of all of them,
// and the files of one read of the tree (7 files of the reader's 1 MiB, with their frames, stay under its 8 MiB a read).
const (
	maxAdded      = 64
	MaxAddedBytes = 8 << 20
	AddedPerRead  = 7
)

var (
	// gradleScripts are the files whose folder gives its .properties files to a Gradle preparation.
	gradleScripts = []string{"settings.gradle", "settings.gradle.kts", "build.gradle", "build.gradle.kts"}
)

// besideScripts gives, sorted, the .properties files beside a settings or build script.
func besideScripts(paths []string) []string {
	beside := map[string]bool{}
	for _, p := range paths {
		if slices.Contains(gradleScripts, path.Base(p)) {
			beside[path.Dir(p)] = true
		}
	}
	var out []string
	for _, p := range paths {
		if beside[path.Dir(p)] && strings.HasSuffix(p, ".properties") && !withheld(p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// GradleAdded gives the data files a Gradle preparation adds to have, its build files: the files the scripts name,
// then the .properties files beside its scripts, none twice and none of have, at most 64 of each of the two. over are
// those past their bound.
func GradleAdded(scripts map[string][]byte, paths, have []string) (add, over []string) {
	seen := map[string]bool{}
	for _, p := range have {
		seen[p] = true
	}
	for _, rule := range [][]string{GradleNamed(scripts, paths), besideScripts(paths)} {
		n := 0
		for _, p := range rule {
			switch {
			case seen[p]:
			case n < maxAdded:
				add, n, seen[p] = append(add, p), n+1, true
			default:
				over = append(over, p)
			}
		}
	}
	// a file one rule left out and the other took is not left out, and none is left out twice
	over = slices.DeleteFunc(over, func(p string) bool {
		done := seen[p]
		seen[p] = true
		return done
	})
	return add, over
}
