package openimage

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Own are the cases whose class holds the name of the test file without its ending: as a word of its own (cart is
// not cart_legacy) where a class of all has it so.
func Own(cases []Case, file string, all ...Case) []Case {
	stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	word := regexp.MustCompile(`(^|\W)` + regexp.QuoteMeta(stem) + `(\W|$)`)
	whole := slices.ContainsFunc(append(all, cases...), func(c Case) bool { return word.MatchString(c.Class) })
	return slices.DeleteFunc(slices.Clone(cases), func(c Case) bool {
		return !strings.Contains(c.Class, stem) || whole && !word.MatchString(c.Class)
	})
}

// Shows is what a report tells of the test by name: "passed", when exactly one case has it, or the parameters of one, and passed; "" for no such
// case; else "not". Cases of the test's own file count alone; where that file has cases and none has the name, a
// case of another class is never a pass.
func Shows(cases []Case, file, name string) string {
	found, other := Matching(cases, file, name)
	if other {
		if slices.ContainsFunc(found, func(c Case) bool { return c.Failed }) {
			return "not"
		}
		return ""
	}
	said := ""
	for i, c := range found {
		if c.Failed || c.Skipped || i > 0 && (c.Class != found[0].Class || c.Name == found[i-1].Name) {
			return "not"
		}
		said = "passed"
	}
	return said
}
