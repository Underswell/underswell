package wire

// Origin is where a job comes from: Kind "task" with its TaskID, or Kind "none".
type Origin struct{ Kind, TaskID string }

// Requirements are matched at claim by OS and Arch; Tools are checked by the runner before step 1.
type Requirements struct {
	OS, Arch string
	Tools    []string
}

// Input is one input of a job. Kind "candidate" names a settled phase commit; Kind "file" is inline.
type Input struct {
	Name, Kind, AttemptID, Commit, ContentDigest, ArchiveSHA256 string
	Size                                                        int64
}

// Step is one command: Argv with no shell, Cwd relative to the workspace, only the explicit Env.
// StdoutArtifact, when set, names the expected artifact its stdout is written to.
type Step struct {
	Argv           []string
	Cwd            string
	Env            map[string]string
	StdoutArtifact string
}

// Expected is an artifact path relative to the workspace.
type Expected struct {
	Path     string
	Required bool
}

// Limits are the job's log head per stream and its artifact total, at most the caps.
type Limits struct{ LogBytes, ArtifactBytes int64 }

// Execution is a job as assigned, frozen at its creation.
type Execution struct {
	Protocol                    int
	ExecutionID, JobID, ClaimID string
	Origin                      Origin
	Product, CreatedBy          string
	Requirements                Requirements
	Inputs                      []Input
	Steps                       []Step
	TimeoutSeconds              int
	ExpectedArtifacts           []Expected
	Limits                      Limits
}

// Heartbeat reports progress (POST /vessel/v1/executions/{id}/heartbeat).
type Heartbeat struct {
	Protocol                 int
	Phase                    string
	Step, ElapsedSeconds     int
	StdoutBytes, StderrBytes int64
}

// HeartbeatReply asks for a cancel; Settled names a server settlement such as abandoned_by_administrator.
type HeartbeatReply struct {
	CancelRequested bool
	Settled         string
}
