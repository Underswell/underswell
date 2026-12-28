package tdd

import "slices"

// Cases of one file with the same full name, as the rows of an it.each with one title, are one test with the worst
// status: failed over skipped over passed. An errored or unknown case never gets here as a result: it fails its file
// first. So a Red needs one of them to fail, a Green and a baseline need all of them to pass.
var joinedRank = map[string]int{"skipped": 1, "failed": 2}

// joinCases is the one test of the cases of one name, nil for none. The failure texts of each failed case stay in their
// own order; the cases are put in the order of those texts, once, so the order in which a runner reports equal cases
// changes nothing. A failed test is also skipped (AlsoSkipped) when any of its cases is skipped or marked so.
func joinCases(cases []*VitestCase) *VitestCase {
	var worst *VitestCase
	var texts [][]string
	also := false
	for _, c := range cases {
		if worst == nil || joinedRank[c.Status] > joinedRank[worst.Status] {
			worst = c
		}
		also = also || c.AlsoSkipped || c.Status == "skipped"
		if c.Status == "failed" {
			texts = append(texts, c.Failures)
		}
	}
	if worst == nil || worst.Status != "failed" {
		return worst
	}
	slices.SortFunc(texts, slices.Compare[[]string])
	both := *worst
	both.Failures = slices.Concat(texts...)
	both.AlsoSkipped = also
	return &both
}
