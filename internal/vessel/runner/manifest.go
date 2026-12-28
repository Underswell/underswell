package runner

import (
	"os"

	"underswell/internal/vessel/wire"
)

// manifest lists every expected artifact: present with its size and sha256 (a regular file in the
// workspace, within the job's artifact limit), or missing with its reason (its producing step did
// not run, or it was not produced). An artifact past the limit is missing (a recorded limit).
func manifest(x wire.Execution, work string, steps []wire.StepResult) []wire.ArtifactEntry {
	out := []wire.ArtifactEntry{}
	ws, err := os.OpenRoot(work)
	if err == nil {
		defer ws.Close()
	}
	var total int64
	for _, e := range x.ExpectedArtifacts {
		a := wire.ArtifactEntry{Path: e.Path, Status: wire.Missing, MissingReason: wire.NotProduced}
		if notRunProducer(x, steps, e.Path) {
			a.MissingReason = wire.ProducingStepNotRun
		}
		if ws != nil {
			info, err := ws.Lstat(e.Path)
			if err == nil && info.Mode().IsRegular() && total+info.Size() <= x.Limits.ArtifactBytes {
				if b, err := ws.ReadFile(e.Path); err == nil && int64(len(b)) == info.Size() {
					total += info.Size()
					a = wire.ArtifactEntry{Path: e.Path, Status: wire.Present, Size: info.Size(), SHA256: wire.Sum(b)}
				}
			}
		}
		out = append(out, a)
	}
	return out
}

// notRunProducer reports whether the step whose stdout is the artifact never ran.
func notRunProducer(x wire.Execution, steps []wire.StepResult, artifact string) bool {
	for i, s := range x.Steps {
		if s.StdoutArtifact == artifact {
			return i >= len(steps) || steps[i].NotRun
		}
	}
	return false
}
