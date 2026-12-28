package tdd

import (
	"slices"
	"strings"
)

// trxSeen gives the tests of f with a failed case and those with a skipped one.
func trxSeen(f VitestFile) (failed, skipped map[string]bool) {
	failed, skipped = map[string]bool{}, map[string]bool{}
	for _, c := range f.Cases {
		k := trxKey(f, c)
		failed[k] = failed[k] || c.Status == "failed"
		skipped[k] = skipped[k] || c.Status == "skipped" || c.AlsoSkipped
	}
	return failed, skipped
}

// trxMerge adds one report's files to those of the earlier reports (a test project with several targets writes one
// report per target). Every case is kept: the stream writer joins the cases of one name into the worst state
// (joined_cases.go). A test that failed in one report and was not executed in another is marked, so the stream says both.
func trxMerge(into, add []VitestFile) []VitestFile {
	for _, f := range add {
		i := slices.IndexFunc(into, func(g VitestFile) bool { return g.Path == f.Path })
		if i < 0 {
			into = append(into, f)
			continue
		}
		g := &into[i]
		if g.Error == "" {
			g.Error = f.Error
		}
		failedBefore, skippedBefore := trxSeen(*g)
		failedNow, skippedNow := trxSeen(f)
		g.Cases = append(g.Cases, f.Cases...)
		for j := range g.Cases {
			c := &g.Cases[j]
			k := trxKey(*g, *c)
			if c.Status == "failed" && (failedBefore[k] && skippedNow[k] || failedNow[k] && skippedBefore[k]) {
				c.AlsoSkipped = true
			}
		}
	}
	slices.SortFunc(into, func(a, b VitestFile) int { return strings.Compare(a.Path, b.Path) })
	return into
}
