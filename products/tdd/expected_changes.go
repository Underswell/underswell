package tdd

import (
	"maps"
	"slices"
)

// expectedChanges splits expected files into the paths the candidate holds and the paths it must not contain.
func expectedChanges(files map[string]string) (adds, removes []string) {
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if files[p] == Absent {
			removes = append(removes, p)
		} else {
			adds = append(adds, p)
		}
	}
	return adds, removes
}
