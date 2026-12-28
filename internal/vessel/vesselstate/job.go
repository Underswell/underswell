package vesselstate

import "underswell/internal/vessel/wire"

// NewJob is a person's request for a job (POST /api/vessel/jobs): the origin, the product, the
// steps, the inline files and the candidates by attempt, the requirements, the expected artifacts,
// the timeout and the limits. Zero limits and timeout take the defaults.
type NewJob struct {
	Product           string
	Origin            wire.Origin
	Requirements      wire.Requirements
	Steps             []wire.Step
	TimeoutSeconds    int
	ExpectedArtifacts []wire.Expected
	Limits            wire.Limits
	Files             []File
	Candidates        []Candidate
}

// File is an inline file input, at most wire.MaxFileInputBytes.
type File struct {
	Name  string
	Bytes []byte
}

// Candidate names a settled phase of the origin task by its attempt; the server builds its archive.
type Candidate struct{ Name, AttemptID string }

// Created names the new job and its one execution.
type Created struct{ JobID, ExecutionID string }
