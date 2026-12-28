package tdd

import (
	"maps"
	"slices"
)

// expectedReasons: each path that differs between the start and final manifests must be listed, and
// each listed path must end with its digest, or be missing from the final manifest when listed as
// absent. The reasons are sorted by path; none means a match.
func expectedReasons(want map[string]string, m [2]ProtectedTests) []string {
	start, final, keys := map[string]ManifestEntry{}, map[string]ManifestEntry{}, slices.Collect(maps.Keys(want))
	for _, e := range m[0].Entries {
		start[e.Path], keys = e, append(keys, e.Path)
	}
	for _, e := range m[1].Entries {
		final[e.Path], keys = e, append(keys, e.Path)
	}
	slices.Sort(keys)
	var rs []string
	for _, p := range slices.Compact(keys) {
		w, listed := want[p]
		s, was := start[p]
		e, in := final[p]
		switch {
		case !listed && (s != e || was != in):
			rs = append(rs, "the candidate changes "+p+", which the task does not list")
		case listed && w == Absent && in:
			rs = append(rs, p+" is listed as absent and is still in the candidate")
		case listed && w != Absent && !in:
			rs = append(rs, p+" is absent, the task expects "+w)
		case listed && w != Absent && e.ContentDigest != w:
			rs = append(rs, p+" is "+e.ContentDigest+", the task expects "+w)
		}
	}
	return rs
}
