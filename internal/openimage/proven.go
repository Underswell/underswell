package openimage

import (
	"path"
	"slices"
)

// Proven is what the cases tell of the one case that is asked for: "failed", "passed", "ambiguous" or "" (no case
// could be it). Loose to doubt: every case that could be it under the widest reading counts. Strict to prove: all
// of them are one case, each fits the name, class, package and file strictly, and none was skipped; else
// "ambiguous". With named, a case must say the file that is asked for.
func Proven(all []Case, file, name string, named bool) string {
	ids, met := map[[3]string]bool{}, map[[2]string]bool{}
	doubt, failed, here, mine, bare, row := false, false, false, false, false, false
	for _, c := range all {
		said, fits := caseFile(c, file)
		own := fits && (said != "" || len(Own([]Case{c}, file, all...)) > 0)
		here = here || own
		if !couldBe(c, file, name) {
			continue
		}
		title, strict := titled(c, file, name)
		class := c.Class
		if class == "" {
			class = c.Suite
		}
		at := [2]string{class, c.Name} // two of one class and name are not told apart
		doubt = doubt || !strict || !fits || c.Skipped || met[at]
		ids[[3]string{said, class, title}], met[at] = true, true
		if slices.Contains(rowed, path.Ext(file)) && title != plain(c.Name) {
			row = true
		} else {
			bare = true
		}
		failed, mine = failed || c.Failed, mine || own
	}
	switch {
	case len(ids) == 0:
		return ""
	case doubt || len(ids) > 1 || row && bare || !mine && (named || here):
		return "ambiguous"
	case failed:
		return "failed"
	}
	return "passed"
}
