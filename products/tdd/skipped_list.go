package tdd

import (
	"fmt"
	"slices"
	"strings"
)

// maxSkippedName bounds one name in a reason, in bytes; maxNamed bounds how many are named.
const maxSkippedName = 200

// skippedList is how many names there are and, sorted and bounded, which.
func skippedList(names []string) string {
	sorted := slices.Sorted(slices.Values(names))
	shown := sorted[:min(len(sorted), maxNamed)]
	for i, name := range shown {
		if len(name) > maxSkippedName {
			shown[i] = strings.ToValidUTF8(name[:maxSkippedName], "") + "..."
		}
	}
	out := fmt.Sprintf("%d: %s", len(names), strings.Join(shown, ", "))
	if more := len(names) - len(shown); more > 0 {
		out += fmt.Sprintf(" and %d more", more)
	}
	return out
}

// caseList is skippedList of the test cases of skips, one for each record. Skips that are all groups are listed as
// they are.
func caseList(skips []Skip) string {
	var cases, groups []string
	for _, k := range skips {
		if k.Group {
			groups = append(groups, k.name())
		} else {
			cases = append(cases, k.name())
		}
	}
	if len(cases) == 0 {
		return skippedList(groups)
	}
	return skippedList(cases)
}
