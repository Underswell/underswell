package jobs

import (
	"bytes"
	"context"
	"fmt"

	"underswell/internal/contentdigest"
	"underswell/internal/storage"
	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

// candidate is the input of a settled phase of the origin task, named by its attempt: its archive,
// whose content digest must equal the phase's settled snapshot digest (else ErrConflict).
func (s *Service) candidate(ctx context.Context, origin wire.Origin, c vesselstate.Candidate) (wire.Input, storage.VesselInput, error) {
	if s.Phases == nil || s.Archiver == nil || origin.Kind != "task" {
		return wire.Input{}, storage.VesselInput{}, fmt.Errorf("%w: a candidate needs a task origin and the candidate archive", vesselstate.ErrInvalid)
	}
	phases, err := s.Phases.Phases(ctx, origin.TaskID)
	if err != nil {
		return wire.Input{}, storage.VesselInput{}, err
	}
	for _, p := range phases {
		if p.AttemptID != c.AttemptID || p.FinalCommit == "" || p.SnapshotDigest == "" {
			continue
		}
		b, err := s.Archiver.Archive(ctx, p.AttemptID, p.FinalCommit)
		if err != nil {
			return wire.Input{}, storage.VesselInput{}, fmt.Errorf("vessel candidate %s: %w", c.Name, err)
		}
		digest, err := contentdigest.Volume(bytes.NewReader(b))
		if err != nil || digest != p.SnapshotDigest {
			return wire.Input{}, storage.VesselInput{}, fmt.Errorf("%w: the archive of %s has content digest %s, not the settled snapshot digest %s (%v)",
				vesselstate.ErrConflict, c.AttemptID, digest, p.SnapshotDigest, err)
		}
		in := wire.Input{Name: c.Name, Kind: "candidate", AttemptID: p.AttemptID, Commit: p.FinalCommit, ContentDigest: digest, ArchiveSHA256: wire.Sum(b), Size: int64(len(b))}
		return in, storage.VesselInput{Name: in.Name, Kind: in.Kind, AttemptID: in.AttemptID, Commit: in.Commit, ContentDigest: digest, ArchiveSHA256: in.ArchiveSHA256, Bytes: b}, nil
	}
	return wire.Input{}, storage.VesselInput{}, fmt.Errorf("%w: no settled phase %s of task %s", vesselstate.ErrNotFound, c.AttemptID, origin.TaskID)
}
