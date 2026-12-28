package tdd

import (
	"encoding/json"
	"strings"

	"underswell/internal/product"
)

// encodeReactBrief is the React lander's brief entry. A dependency change brings no expected files: its brief is given false, so
// the expected-files gate passes and the deps-files gate judges the change. Any other input is briefed as before.
func encodeReactBrief(f product.BriefFacts) (json.RawMessage, error) {
	if _, isDeps, err := reactDepsOf(f.Input); isDeps {
		if err != nil {
			return nil, err
		}
		return encode(KindExpectedFiles, ExpectedBrief{Version: EvidenceVersion})
	}
	return encodeReactExpectedBrief(f)
}

// reactDepsPrompt is the text the agent of a dependency change is given before the instruction: the rules of the change. Any
// other input is given none, so its prompt is the instruction alone.
func reactDepsPrompt(f product.BriefFacts) (string, error) {
	d, isDeps, err := reactDepsOf(f.Input)
	if err != nil || !isDeps {
		return "", err
	}
	nl := string(rune(10))
	return strings.Join([]string{
		"This task is a dependency change, not a code change.",
		"Edit only " + strings.Join(d.Dependencies, ", ") + ", and in it only the dependencies and devDependencies objects: add, upgrade or remove a package.",
		"Write every version as an exact version such as 1.2.3: no range, tag, git, file or URL.",
		"Change no other key, not package-lock.json and no other file. You cannot run npm: the lock file is regenerated after your commit.",
		"Record your change with the commit tool.",
	}, nl), nil
}
