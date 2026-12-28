package jobs

import (
	"cmp"
	"context"
	"fmt"

	"underswell/internal/storage"
	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

// execution is the job's execution before its inputs: the request with the defaults filled.
func execution(j vesselstate.NewJob, createdBy string) wire.Execution {
	x := wire.Execution{Protocol: wire.Protocol, ExecutionID: newID(), JobID: newID(), Origin: j.Origin, Product: j.Product,
		CreatedBy: createdBy, Requirements: j.Requirements, Steps: j.Steps, TimeoutSeconds: j.TimeoutSeconds,
		ExpectedArtifacts: j.ExpectedArtifacts, Limits: j.Limits}
	if x.TimeoutSeconds == 0 {
		x.TimeoutSeconds = wire.DefaultTimeoutSeconds
	}
	if x.Limits.LogBytes == 0 {
		x.Limits.LogBytes = wire.DefaultLogBytes
	}
	if x.Limits.ArtifactBytes == 0 {
		x.Limits.ArtifactBytes = wire.MaxArtifactBytes
	}
	return x
}

// Create builds the job's execution (a product with a remote job fills the steps a request leaves
// out), checks it as a runner would before and after each candidate's archive, and stores it with
// its inputs. A request a runner must not run is vesselstate.ErrInvalid.
func (s *Service) Create(ctx context.Context, j vesselstate.NewJob, createdBy string) (vesselstate.Created, error) {
	x := execution(j, createdBy)
	var inputs []storage.VesselInput
	for _, f := range j.Files {
		sum := wire.Sum(f.Bytes)
		x.Inputs = append(x.Inputs, wire.Input{Name: f.Name, Kind: "file", ArchiveSHA256: sum, Size: int64(len(f.Bytes))})
		inputs = append(inputs, storage.VesselInput{Name: f.Name, Kind: "file", ArchiveSHA256: sum, Bytes: f.Bytes})
	}
	if r := s.Remotes[j.Product]; r != nil && len(j.Steps) == 0 {
		rj := r.Job()
		x.Requirements, x.Steps, x.ExpectedArtifacts = rj.Requirements, rj.Steps, rj.ExpectedArtifacts
		x.TimeoutSeconds = cmp.Or(j.TimeoutSeconds, rj.TimeoutSeconds)
	}
	for i := 0; i <= len(j.Candidates); i++ {
		if err := x.Check(); err != nil {
			return vesselstate.Created{}, fmt.Errorf("%w: %v", vesselstate.ErrInvalid, err)
		}
		if i == len(j.Candidates) {
			break
		}
		in, row, err := s.candidate(ctx, x.Origin, j.Candidates[i])
		if err != nil {
			return vesselstate.Created{}, err
		}
		x.Inputs, inputs = append(x.Inputs, in), append(inputs, row)
	}
	spec, err := wire.Encode(x)
	if err != nil {
		return vesselstate.Created{}, err
	}
	err = s.Store.CreateJob(ctx, storage.VesselJob{ID: x.JobID, ExecutionID: x.ExecutionID, OriginKind: x.Origin.Kind,
		OriginTaskID: x.Origin.TaskID, Product: x.Product, CreatedBy: createdBy, OS: x.Requirements.OS, Arch: x.Requirements.Arch,
		TimeoutSeconds: x.TimeoutSeconds, Spec: spec, Inputs: inputs})
	if err != nil {
		return vesselstate.Created{}, err
	}
	return vesselstate.Created{JobID: x.JobID, ExecutionID: x.ExecutionID}, nil
}
