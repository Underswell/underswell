package product

import (
	"slices"
	"time"

	"underswell/internal/vessel/wire"
)

// RemoteSpec is the job the engine creates for t: the requirements, the argv of each step, the expected artifacts and the
// timeout in whole seconds, all copies. ok is false when t runs in the sandbox.
func (t Tool) RemoteSpec() (job RemoteJob, ok bool) {
	e := t.Exec
	if e == nil {
		return RemoteJob{}, false
	}
	job = RemoteJob{
		Requirements:      wire.Requirements{OS: e.Requirements.OS, Arch: e.Requirements.Arch, Tools: slices.Clone(e.Requirements.Tools)},
		ExpectedArtifacts: slices.Clone(e.ExpectedArtifacts),
		TimeoutSeconds:    int(e.Timeout / time.Second),
	}
	for _, s := range e.Steps {
		job.Steps = append(job.Steps, wire.Step{Argv: slices.Clone(s.Argv)})
	}
	return job, true
}
