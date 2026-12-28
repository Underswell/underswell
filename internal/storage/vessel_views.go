package storage

import "time"

// VesselReader reads jobs as uw_reader, through 015's views.
type VesselReader struct{ d *ReaderDB }

// VesselReaderOf is the vessel reads over this pool.
func VesselReaderOf(d *ReaderDB) *VesselReader { return &VesselReader{d: d} }

// VesselJobView is one job with its live progress and, once settled, its result and artifacts.
type VesselJobView struct {
	JobID, ExecutionID, OriginKind, OriginTaskID, Product, CreatedBy, RunnerID, RunnerPhase string
	Spec                                                                                    []byte
	CreatedAt                                                                               time.Time
	AssignedAt, HeartbeatAt, CancelRequestedAt, SettledAt                                   *time.Time
	Result                                                                                  *VesselResultView
	Artifacts                                                                               []VesselArtifactView
}

// VesselResultView is the settled result row; Result holds the sealed bytes.
type VesselResultView struct {
	Source, RunnerID, Outcome, Reason, ResultDigest, AckID string
	EvidenceComplete                                       bool
	ArtifactCount                                          int
	Result                                                 []byte
	StoredAt                                               time.Time
}

// VesselArtifactView is one settled artifact with its bytes.
type VesselArtifactView struct {
	Path, SHA256 string
	Size         int64
	Bytes        []byte
}
