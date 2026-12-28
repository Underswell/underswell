package tdd

import (
	"regexp"
	"strconv"
	"strings"
)

// withoutIdentities is text with each identity of form replaced by the number of its first appearance, so one object
// printed twice stays one and two objects stay two.
func withoutIdentities(form *regexp.Regexp, text string) string {
	var out strings.Builder
	numbers := map[string]int{}
	end := 0
	stands := standing(form, text)
	for _, m := range form.FindAllStringSubmatchIndex(text, -1) {
		for g := 2; g < len(m); g += 2 {
			if m[g] < 0 || !stands(m[g], m[g+1]) {
				continue
			}
			id := text[m[g]:m[g+1]]
			if numbers[id] == 0 {
				numbers[id] = len(numbers) + 1
			}
			out.WriteString(text[end:m[g]])
			out.WriteString(identityMark + strconv.Itoa(numbers[id]))
			end = m[g+1]
		}
	}
	out.WriteString(text[end:])
	return out.String()
}

// sameButIdentities reports whether two witnesses of one test differ only in the identities the runner of argv prints.
func sameButIdentities(argv []string, a, b FailureWitness) bool {
	if len(argv) < 2 || identityForms[argv[1]] == nil || a.TestName != b.TestName {
		return false
	}
	for _, w := range []FailureWitness{a, b} {
		if len(w.AssertionOutput) > MaxWitnessBytes || strings.Contains(w.AssertionOutput, identityMark) {
			return false
		}
	}
	form := identityForms[argv[1]]
	return withoutIdentities(form, a.AssertionOutput) == withoutIdentities(form, b.AssertionOutput)
}
