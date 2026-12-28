package tdd

import (
	"encoding/json"
	"regexp"
	"slices"
)

// observerRelease is a release version of a package manifest, its major number first: no pre-release, no leading zero.
var observerRelease = regexp.MustCompile("^(0|[1-9][0-9]*)([.](0|[1-9][0-9]*)){2}([+][0-9A-Za-z-]+([.][0-9A-Za-z-]+)*)?$")

// observerVersion is the version of the installed Vitest under the exact field "version", or nothing.
func observerVersion(sys ObserverSystem) string {
	raw, err := sys.ReadFile("/node_modules/vitest/package.json")
	if err != nil {
		return ""
	}
	var manifest map[string]any
	if json.Unmarshal(raw, &manifest) != nil {
		return ""
	}
	version, _ := manifest["version"].(string)
	return version
}

// observerBelowTwo reports whether the installed Vitest names a release below 2.
func observerBelowTwo(sys ObserverSystem) bool {
	m := observerRelease.FindStringSubmatch(observerVersion(sys))
	return m != nil && (m[1] == "0" || m[1] == "1")
}

// observerBeforeNone is a release below 4.1.0, the first whose command line takes the snapshot mode "none".
var observerBeforeNone = regexp.MustCompile("^([0-3]|4[.]0)[.]")

// observerUpdateWords is the runner step of a -node run: from 4.1.0 the word --update=none wins over test.update,
// UPDATE_SNAPSHOT and define, so no repeat of a test can queue a snapshot write and then clear its count. Before 4.1.0
// CI=1 leaves only "none" or "all", which the summary shows. A version that is no release gets the word too: a Vitest
// that does not know it updates all snapshots or runs nothing, and the run is refused.
func observerUpdateWords(sys ObserverSystem, argv []string) []string {
	version := observerVersion(sys)
	if observerRelease.MatchString(version) && observerBeforeNone.MatchString(version) {
		return argv
	}
	return append(slices.Clone(argv), "--update=none")
}

// observerFileSuite drops the unnamed suite of the test file, which Vitest 1 puts first in every case's titles (Vitest
// 2 and later do not): without this every case of Vitest 1 has an empty title and no test name. It then marks the cases
// outside every describe.
func observerFileSuite(sys ObserverSystem, files []VitestFile) []VitestFile {
	if observerBelowTwo(sys) {
		for _, f := range files {
			for i, c := range f.Cases {
				if len(c.Titles) > 0 && c.Titles[0] == "" {
					f.Cases[i].Titles = c.Titles[1:]
				}
			}
		}
	}
	return outsideEveryDescribe(files)
}
