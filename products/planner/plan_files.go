package planner

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"underswell/internal/product"
	"underswell/internal/sandbox"
)

// The Planner's reader of the project's plan files and its gate.
const (
	KindPlanFiles    = "planner/plan-files"
	SubjectPlanFiles = "planner/plan-files/final"
	ToolPlanFiles    = "plan-files"
	GatePlanCheck    = "plan-check"
)

// PlanFiles is the reader's payload: the commit it read and each file the check reads, by path.
type PlanFiles struct {
	Commit string
	Files  map[string]string
}

// kept is whether CheckFiles reads name: plans/, the owner paths file and the decision ledgers.
func kept(name string) bool {
	ledger, ok := strings.CutPrefix(name, "docs/decisions/ledger-")
	return strings.HasPrefix(name, "plans/") || name == "products/owner-paths.txt" || ok && strings.HasSuffix(ledger, ".md") && !strings.Contains(ledger, "/")
}

// planFilesResult reads the tar the approved reader wrote, whole, keeping regular UTF-8 files only.
func planFilesResult(commit string, r sandbox.ExecResult) (product.Output, error) {
	if r.TimedOut || r.ExitCode != 0 || r.StdoutTotal != int64(len(r.Stdout)) {
		return product.Output{}, fmt.Errorf("plan-files: exit %d, timed out %v, %d of %d bytes kept", r.ExitCode, r.TimedOut, len(r.Stdout), r.StdoutTotal)
	}
	out := PlanFiles{Commit: commit, Files: map[string]string{}}
	tr := tar.NewReader(bytes.NewReader(r.Stdout))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return product.Output{}, fmt.Errorf("plan-files: %w", err)
		}
		if name := strings.TrimSuffix(h.Name, "/"); kept(name) && h.Typeflag != tar.TypeDir {
			b, err := io.ReadAll(tr)
			if h.Typeflag != tar.TypeReg || err != nil || !utf8.Valid(b) || path.Clean(name) != name {
				return product.Output{}, fmt.Errorf("plan-files: %s is not a regular UTF-8 file", name)
			}
			out.Files[name] = string(b)
		}
	}
	raw, err := json.Marshal(out)
	return product.Output{Payload: raw}, err
}
