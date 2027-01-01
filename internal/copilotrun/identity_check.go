package copilotrun

import (
	"fmt"
	"strings"
)

// CheckSetup reads an identity's stderr: what to keep as evidence and why the turn may not count.
// A sign-in that failed before the program could say anything is told in its own words; the program
// writes those on stderr only. A network fault is kept as its kind and is no fault of the setup.
func CheckSetup(stderr string) (map[string]any, string) {
	payload := map[string]any{}
	var problem string
	for _, f := range []struct{ marker, name, want string }{
		{MarkerVersion, "version", PinnedVersion}, {MarkerToken, "token", "present"},
	} {
		var found []string
		for _, line := range strings.Split(stderr, "\n") {
			if v, ok := strings.CutPrefix(line, f.marker); ok {
				found = append(found, v)
			}
		}
		wrong := ""
		if len(found) != 1 {
			wrong = fmt.Sprintf("the identity recorded the %s %d times, want 1", f.name, len(found))
		} else if payload[f.name] = found[0]; found[0] != f.want {
			wrong = fmt.Sprintf("the %s is %q, want %q", f.name, found[0], f.want)
		}
		if problem == "" {
			problem = wrong
		}
	}
	if why, ok := StderrWhy(stderr); ok {
		if payload["kind"] = why.Kind; why.Kind != "cut" {
			problem = why.En
		}
	}
	return payload, problem
}
