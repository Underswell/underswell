package wire

import (
	"errors"
	"fmt"
)

// Check refuses an execution that a runner must not run: bad ids, no step, an empty argv, a path
// outside the workspace, a reserved or malformed variable, a stdout artifact that is not expected,
// an input without its digests, or limits above the caps.
func (x Execution) Check() error {
	switch {
	case x.Protocol != Protocol:
		return fmt.Errorf("vessel: protocol %d is not %d", x.Protocol, Protocol)
	case !IsUUID(x.ExecutionID) || !IsUUID(x.JobID):
		return errors.New("vessel: execution and job ids must be UUIDs")
	case x.Origin.Kind == "task" && !IsUUID(x.Origin.TaskID), x.Origin.Kind == "none" && x.Origin.TaskID != "":
		return errors.New("vessel: a task origin names its task, a none origin names nothing")
	case x.Origin.Kind != "task" && x.Origin.Kind != "none":
		return errors.New("vessel: origin kind must be task or none")
	case !productRE.MatchString(x.Product):
		return errors.New("vessel: bad product name")
	case !osArchRE.MatchString(x.Requirements.OS) || !osArchRE.MatchString(x.Requirements.Arch):
		return errors.New("vessel: requirements need an os and an arch")
	case len(x.Steps) == 0:
		return errors.New("vessel: an execution has at least one step")
	case x.TimeoutSeconds < 1:
		return errors.New("vessel: the timeout must be positive")
	case x.Limits.LogBytes < 1 || x.Limits.LogBytes > MaxLogBytes:
		return errors.New("vessel: the log limit is outside 1 byte to the cap")
	case x.Limits.ArtifactBytes < 1 || x.Limits.ArtifactBytes > MaxArtifactBytes:
		return errors.New("vessel: the artifact limit is outside 1 byte to the cap")
	}
	for _, t := range x.Requirements.Tools {
		if !toolRE.MatchString(t) {
			return fmt.Errorf("vessel: bad tool name %q", t)
		}
	}
	expected := map[string]bool{}
	for _, a := range x.ExpectedArtifacts {
		if !RelPath(a.Path) || len(a.Path) > 1024 || expected[a.Path] {
			return fmt.Errorf("vessel: bad or repeated artifact path %q", a.Path)
		}
		expected[a.Path] = true
	}
	for i, s := range x.Steps {
		if err := s.check(expected); err != nil {
			return fmt.Errorf("vessel: step %d: %w", i+1, err)
		}
	}
	return checkInputs(x.Inputs)
}
