package wire

// Outcomes of a result. The runner reports the first six; the server settles the last two.
const (
	Completed     = "completed"
	RejectedInput = "rejected_input"
	NotExecuted   = "not_executed"
	Cancelled     = "cancelled_confirmed"
	TimedOut      = "timeout_confirmed"
	Interrupted   = "interrupted"
	Withdrawn     = "withdrawn"
	Abandoned     = "abandoned_by_administrator"
)

// Reasons that go with an outcome.
const (
	ReasonArchiveDigest = "archive_digest"
	ReasonContentDigest = "content_digest"
	ReasonToolMissing   = "tool_missing"
	ReasonIncomplete    = "incomplete"
)

// Confirmed is the only termination a sealed result carries: every process of the job has ended.
const Confirmed = "confirmed"

// Artifact statuses, the reasons of a missing artifact, and a step's error when its tool is missing.
const (
	Present             = "present"
	Missing             = "missing"
	ProducingStepNotRun = "producing_step_not_run"
	NotProduced         = "not_produced"
	ErrorToolMissing    = "tool_missing"
)

// Sources of a settled result: the runner's delivery, or the server's withdrawn or abandoned row.
const (
	SourceRunner = "runner"
	SourceServer = "server"
)

// The statements every read of remote evidence carries (trust boundary).
const (
	RemoteEvidenceLabel  = "remote, administrator-managed host; not isolated verification"
	SideEffectsStatement = "external side effects of the commands were not observed"
)

// Defaults of a job that names none.
const (
	DefaultLogBytes       = 64 << 10
	DefaultTimeoutSeconds = 3600
)
