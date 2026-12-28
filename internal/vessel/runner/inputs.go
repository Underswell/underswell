package runner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"

	"underswell/internal/contentdigest"
	"underswell/internal/vessel/wire"
)

// fetchInputs reads every input, checks it and lays it in the workspace: the archive's sha256 (and
// size), then for a candidate the content digest recomputed with internal/contentdigest. A mismatch
// returns its reason (archive_digest or content_digest) with the digests computed; no step runs.
func (r *Runner) fetchInputs(ctx context.Context, x wire.Execution, dir string) ([]wire.InputCheck, string, error) {
	work, inputs := filepath.Join(dir, "work"), filepath.Join(dir, "inputs")
	for _, d := range []string{work, inputs} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, "", err
		}
	}
	ws, err := os.OpenRoot(work)
	if err != nil {
		return nil, "", err
	}
	defer ws.Close()
	var checks []wire.InputCheck
	seen := map[string]bool{}
	for _, in := range x.Inputs {
		var b []byte
		err := r.retry(ctx, true, func(ctx context.Context) (err error) {
			b, err = r.Client.Input(ctx, x.ExecutionID, in.Name)
			return err
		})
		if err != nil {
			return checks, "", err
		}
		if r.Hooks.FlipInput != nil && len(b) > 0 {
			r.Hooks.FlipInput(b)
		}
		// A candidate saved by an interrupted attempt is read back before it is overwritten: only
		// an identical archive that passes both digest checks again is replayed.
		savedPath := filepath.Join(inputs, in.Name)
		var saved []byte
		replay := false
		if in.Kind != "file" {
			prev, rerr := os.ReadFile(savedPath)
			saved, replay = prev, rerr == nil
		}
		if err := os.WriteFile(savedPath, b, 0o600); err != nil {
			return checks, "", err
		}
		chk := wire.InputCheck{Name: in.Name, ArchiveSHA256: wire.Sum(b)}
		if chk.ArchiveSHA256 != in.ArchiveSHA256 || int64(len(b)) != in.Size {
			return append(checks, chk), wire.ReasonArchiveDigest, nil
		}
		if in.Kind == "file" {
			if seen[in.Name] {
				return append(checks, chk), wire.ReasonContentDigest, nil
			}
			seen[in.Name] = true
			if err := writeLaidFile(ws, in.Name, b, 0o644); err != nil {
				return checks, "", err
			}
			checks = append(checks, chk)
			continue
		}
		chk.ContentDigest, err = contentdigest.Volume(bytes.NewReader(b))
		if err != nil || chk.ContentDigest != in.ContentDigest {
			return append(checks, chk), wire.ReasonContentDigest, nil
		}
		lay := extract
		if replay && bytes.Equal(saved, b) {
			lay = replayExtract
		}
		if lay(ws, b, seen) != nil {
			return append(checks, chk), wire.ReasonContentDigest, nil
		}
		checks = append(checks, chk)
	}
	return checks, "", nil
}
