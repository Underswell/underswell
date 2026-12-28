package wire

import "time"

// InputCheck is what the runner computed for one input.
type InputCheck struct{ Name, ArchiveSHA256, ContentDigest string }

// Log is the head of one stream: Head holds at most the job's LogBytes.
type Log struct {
	Head            []byte
	Total, Retained int64
	Truncated       bool
}

// StepResult is one step: Exit is nil when the step has no exit (not run, or a tool missing).
type StepResult struct {
	N              int
	Exit           *int
	Error          string
	DurationMillis int64
	NotRun         bool
	Stdout, Stderr Log
}

// ArtifactEntry is one expected artifact in the manifest.
type ArtifactEntry struct {
	Path, Status          string
	Size                  int64
	SHA256, MissingReason string
}

// Result is sealed once by the runner; its digest is the sha256 of the exact sealed bytes.
type Result struct {
	Protocol                        int
	ExecutionID, ClaimID            string
	Inputs                          []InputCheck
	OS, Arch, Kernel, RunnerVersion string
	BinarySHA256                    string
	Tools                           []Tool
	Steps                           []StepResult
	Outcome, Reason, Termination    string
	Artifacts                       []ArtifactEntry
	SealedAt                        time.Time
}

// ArtifactBytes carries one present artifact's bytes in a delivery.
type ArtifactBytes struct {
	Path  string
	Bytes []byte
}

// Delivery is POST /vessel/v1/executions/{id}/result: the sealed result bytes and the artifacts.
type Delivery struct {
	Protocol  int
	Result    []byte
	Artifacts []ArtifactBytes
}

// Ack confirms a stored delivery, never a verdict; a redelivery gets the same Ack.
type Ack struct {
	AckID, ResultDigest string
	StoredAt            time.Time
}
