package product

import (
	"fmt"
	"time"

	"underswell/internal/vessel/wire"
)

// RemoteExec is set on a Tool that runs on another machine through a UW Vessel job, not in the sandbox (part SWX1a). It
// is separate from Product.Remote: the job is fixed, approved data, its result becomes the payload of a ledger entry,
// and it has no start step. The core never reads what a result means.
type RemoteExec struct {
	Requirements      wire.Requirements // the machine the job needs: OS, architecture and the tools it names
	Steps             []RemoteStep      // the commands, in order; each is a command the owner approved by name
	ExpectedArtifacts []wire.Expected   // what the job must leave in its workspace
	Timeout           time.Duration     // of the whole execution
	// Result turns the settled run on commit into the payload of the ledger entry; no I/O. An error errors the attempt.
	Result func(commit string, r RemoteRun) (Output, error)
}

// RemoteStep is one command: the owner's name of it and its argv, which must equal the approved one.
type RemoteStep struct {
	Name string
	Argv []string
}

// RemoteRun is a settled remote job as Result gets it: outcome and reason, whether every required artifact is present,
// the sealed result bytes and the artifacts by path.
type RemoteRun struct {
	Outcome, Reason string
	Complete        bool
	Sealed          []byte
	Artifacts       map[string][]byte
}

// RemoteResult is the payload of the ledger entry of a settled remote run of t on commit.
func (t Tool) RemoteResult(commit string, r RemoteRun) (Output, error) {
	if t.Exec == nil || t.Exec.Result == nil {
		return Output{}, fmt.Errorf("tool %q has no remote result function", t.Name)
	}
	return t.Exec.Result(commit, r)
}
