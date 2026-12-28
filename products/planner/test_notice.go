package planner

import (
	"encoding/json"
	"slices"
	"strings"

	"underswell/internal/plan"
	"underswell/products/tdd"
)

// testsNotice is the line a passing plan-base gate shows the person before the approval when no path of the base commit is
// named as a test file of any language of the new plans' entries. It refuses nothing: an entry input that cannot be read, or a
// language with no rule, gives no line.
func testsNotice(files map[string]string, base map[string]string) string {
	var languages []string
	for name, text := range files {
		parts := strings.Split(name, "/")
		if len(parts) != 4 || parts[0] != "plans" || name != "plans/"+parts[1]+"/"+plan.InputFile(parts[2]) {
			continue
		}
		if _, old := base["plans/"+parts[1]+"/plan.json"]; old {
			continue
		}
		var in struct{ Language string }
		if json.Unmarshal([]byte(text), &in) != nil {
			return ""
		}
		if in.Language == "" {
			in.Language = "go"
		}
		languages = append(languages, in.Language)
	}
	slices.Sort(languages)
	var said []string
	for _, language := range slices.Compact(languages) {
		names, match, ok := tdd.TestFiles(language)
		if !ok {
			return ""
		}
		for path := range base {
			if match(path) {
				return ""
			}
		}
		said = append(said, language+": "+names)
	}
	if len(said) == 0 {
		return ""
	}
	return "no file here has a name that Underswell takes as a test file (" + strings.Join(said, "; ") + "); a TDD entry adds one"
}
