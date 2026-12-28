package product

import (
	"fmt"
	"slices"
	"time"
)

// remoteProblems lists what is wrong with e: the machine it needs, its steps against the owner's list (approved gives the
// approved argv of a name), its artifacts, its timeout and its result function.
func (e RemoteExec) remoteProblems(approved func(name string) ([]string, bool)) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if e.Requirements.OS == "" || e.Requirements.Arch == "" {
		add("no operating system and architecture")
	}
	if len(e.Steps) == 0 {
		add("no step")
	}
	names := map[string]bool{}
	for _, s := range e.Steps {
		want, ok := approved(s.Name)
		switch {
		case names[s.Name]:
			add("two steps are named %q", s.Name)
		case !ok:
			add("step %q is not a command the owner approved by name", s.Name)
		case !slices.Equal(s.Argv, want):
			add("step %q runs %q, not the approved argv %q", s.Name, s.Argv, want)
		}
		names[s.Name] = true
	}
	paths := map[string]bool{}
	for _, a := range e.ExpectedArtifacts {
		if a.Path == "" || paths[a.Path] {
			add("expected artifact %q is empty or repeated", a.Path)
		}
		paths[a.Path] = true
	}
	if e.Timeout < time.Second || e.Timeout%time.Second != 0 {
		add("the timeout is not a whole number of seconds, at least one")
	}
	if e.Result == nil {
		add("no result function")
	}
	return out
}
