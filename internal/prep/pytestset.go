package prep

import (
	"slices"
)

// Underswell's pinned pytest set. The observer runs python3 -m pytest from the prepared volume, so a Python project
// whose requirements name no pytest gets the set of images/sandbox/python/requirements.txt added to the list the pip
// recipe renders. The pins are the file's; a check in this package reads the file and fails when they differ.

// PytestPin is one pin of the set: the distribution, its version and the sha256 of its wheel.
type PytestPin struct{ Name, Version, SHA256 string }

// PytestSet is the pinned set, in the order of the file.
var PytestSet = []PytestPin{
	{"iniconfig", "2.3.1", "9121e2c1fdb355232495be3194c8dfe87ccc2d5dee45947b78e68f499790d7a7"},
	{"packaging", "26.4", "81383611a09c1bc0b08b76e0fd5829d7c6824c65b27a6aee339da133f4233ea2"},
	{"pluggy", "1.7.0", "7dd7b0d8832ba3cb632c306926ded123429211b83641b35dc5c41ad2d34f9bec"},
	{"pytest", "8.3.4", "50e16d954148559c9a74109af1eaf0c945ba2d8f30f0a3d3335edde19788b6f6"},
}

// PytestRefusal is the diagnostic of a project that excludes pytest.
const PytestRefusal = "pytest excluded: the observer cannot run"

// ExcludesPytest says whether the project's exclusions name pytest: the set is not added and the preparation is refused.
func ExcludesPytest(excluded []string) bool {
	return slices.ContainsFunc(excluded, func(e string) bool { return normal(e) == "pytest" })
}
