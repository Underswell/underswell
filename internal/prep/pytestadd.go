package prep

import (
	"errors"
	"slices"
	"strings"
)

// WithPytestSet adds to the rendered list the pins of the set whose distribution the list does not install on the sandbox at
// python, with their hashes when the list is hashed (the tool says so, or any line of it sets a hash: pip then checks every pin),
// and says which it added. A list that installs pytest is returned as it is: the project's pin wins. A name of the set that
// the project excluded is refused, whoever would bring it back (pytest needs the other three).
func WithPytestSet(kept string, hashed bool, python string, excluded []string) (string, []string, error) {
	have, listHashed, err := effectiveNames(kept, python)
	if err != nil {
		return "", nil, err
	}
	for _, e := range excluded {
		if slices.ContainsFunc(PytestSet, func(p PytestPin) bool { return p.Name == normal(e) }) {
			return "", nil, errors.New("prep: " + normal(e) + " is excluded, and pytest, which the observer runs, needs it: " + PytestRefusal)
		}
	}
	if slices.Contains(have, "pytest") {
		return kept, nil, nil
	}
	hashed = hashed || listHashed
	out, added := kept, []string{}
	if out != "" && !strings.HasSuffix(out, nl) {
		out += nl
	}
	for _, p := range PytestSet {
		if slices.Contains(have, p.Name) {
			continue
		}
		line := p.Name + "==" + p.Version
		if hashed {
			line += " --hash=sha256:" + p.SHA256
		}
		out, added = out+line+nl, append(added, p.Name+"=="+p.Version)
	}
	return out, added, nil
}

// PytestNotice is the notice the preparation's evidence carries when the set was added.
func PytestNotice(added []string) string {
	return "pytest set added: " + strings.Join(added, " ") + " (the requirements name no pytest)"
}
