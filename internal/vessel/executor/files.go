package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"underswell/internal/vessel/wire"
)

// step opens the step's log files (stdout into its artifact when it names one) and runs it.
func (j Job) step(ws *os.Root, n int, s wire.Step, deadline time.Time) (wire.StepResult, stop, bool, error) {
	var out *os.File
	var err error
	outPath := LogPath(j.LogDir, n, "stdout")
	if s.StdoutArtifact != "" {
		outPath = filepath.Join(j.Workspace, s.StdoutArtifact)
		if err = ws.MkdirAll(filepath.Dir(s.StdoutArtifact), 0o755); err == nil {
			out, err = ws.OpenFile(s.StdoutArtifact, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		}
	} else {
		out, err = os.Create(outPath)
	}
	if err != nil {
		return wire.StepResult{N: n, Error: fmt.Sprintf("stdout: %v", err)}, none, false, nil
	}
	defer out.Close()
	errf, err := os.Create(LogPath(j.LogDir, n, "stderr"))
	if err != nil {
		return wire.StepResult{N: n}, none, false, err
	}
	defer errf.Close()
	res, why, started, err := runStep(j, n, s, deadline, out, errf)
	res.Stdout = Head(outPath, j.LogBytes)
	res.Stderr = Head(errf.Name(), j.LogBytes)
	return res, why, started, err
}

// LogPath is the file of one stream of step n.
func LogPath(dir string, n int, stream string) string {
	return filepath.Join(dir, fmt.Sprintf("step-%d.%s", n, stream))
}
