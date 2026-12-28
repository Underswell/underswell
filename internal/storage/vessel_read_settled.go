package storage

import (
	"context"
	"fmt"
)

// settled fills the job's settled result and artifacts.
func (r *VesselReader) settled(ctx context.Context, v *VesselJobView) error {
	var res VesselResultView
	err := r.d.pool.QueryRow(ctx, "SELECT source, coalesce(runner_id::text, ''), outcome, reason, result_digest, ack_id::text, evidence_complete, artifact_count, result, stored_at FROM settled_vessel_results WHERE execution_id = $1",
		v.ExecutionID).Scan(&res.Source, &res.RunnerID, &res.Outcome, &res.Reason, &res.ResultDigest, &res.AckID, &res.EvidenceComplete, &res.ArtifactCount, &res.Result, &res.StoredAt)
	if err != nil {
		return fmt.Errorf("vessel result of %s: %w", v.ExecutionID, err)
	}
	v.Result = &res
	rows, err := r.d.pool.Query(ctx, "SELECT path, sha256, size, bytes FROM settled_vessel_artifacts WHERE execution_id = $1 ORDER BY path", v.ExecutionID)
	if err != nil {
		return fmt.Errorf("vessel artifacts of %s: %w", v.ExecutionID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var a VesselArtifactView
		if err := rows.Scan(&a.Path, &a.SHA256, &a.Size, &a.Bytes); err != nil {
			return fmt.Errorf("vessel artifacts of %s: %w", v.ExecutionID, err)
		}
		v.Artifacts = append(v.Artifacts, a)
	}
	return rows.Err()
}
