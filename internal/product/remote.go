package product

import "underswell/internal/vessel/wire"

// Remote is set by a product that builds UW Vessel jobs for a settled phase of its task and reads
// their settled results; nil builds none. The core stores and runs the job and never judges it:
// Read is the product's reading, labelled remote.
type Remote struct {
	// Job is the job for one candidate input, the phase's tree in the workspace root.
	Job func() RemoteJob
	// Read reads a settled result: its outcome and reason, whether every required artifact is
	// present, the sealed result bytes and the artifacts by path.
	Read func(outcome, reason string, complete bool, sealed []byte, artifacts map[string][]byte) RemoteReading
}

// RemoteJob is what the product sets in the job; the person sends only the origin and the candidate.
type RemoteJob struct {
	Requirements      wire.Requirements
	Steps             []wire.Step
	ExpectedArtifacts []wire.Expected
	TimeoutSeconds    int
}

// RemoteReading is the product's reading of a settled remote result with its trust label.
type RemoteReading struct {
	Reading, Detail, Trust string
}
