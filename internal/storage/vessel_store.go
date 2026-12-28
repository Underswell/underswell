package storage

import "github.com/jackc/pgx/v5/pgxpool"

// VesselStore is the UW Vessel adapter on uw_engine: jobs, claims, heartbeats, cancels and the
// result transaction. Reads for people are on uw_reader.
type VesselStore struct{ pool *pgxpool.Pool }

// NewVesselStore wraps a pool connected as uw_engine.
func NewVesselStore(pool *pgxpool.Pool) *VesselStore { return &VesselStore{pool: pool} }

// VesselInput is one input row: a candidate archive or an inline file, with its bytes.
type VesselInput struct {
	Name, Kind, AttemptID, Commit, ContentDigest, ArchiveSHA256 string
	Bytes                                                       []byte
}

// VesselJob is a job as created: Spec is its execution without the claim id, frozen here.
type VesselJob struct {
	ID, ExecutionID                                        string
	OriginKind, OriginTaskID, Product, CreatedBy, OS, Arch string
	TimeoutSeconds                                         int
	Spec                                                   []byte
	Inputs                                                 []VesselInput
}

func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}
