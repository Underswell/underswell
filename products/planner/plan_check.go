package planner

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"underswell/internal/plan"
	"underswell/internal/product"
)

// decodePlanFiles reads the reader's payload strictly.
func decodePlanFiles(raw []byte) (PlanFiles, error) {
	var p PlanFiles
	err := plan.DecodeStrict(raw, &p)
	if err == nil && (p.Commit == "" || p.Files == nil) {
		err = errors.New("plan files without a commit or files")
	}
	return p, err
}

// agreePlanFiles: the verifier's re-run read the same files at the same commit.
func agreePlanFiles(commit string, recorded, rerun json.RawMessage) product.Agreement {
	r, err := decodePlanFiles(recorded)
	v, verr := decodePlanFiles(rerun)
	if err != nil || verr != nil || r.Commit != commit || v.Commit != commit || !maps.Equal(r.Files, v.Files) {
		return product.Agreement{Reason: fmt.Sprintf("the plan files differ (%v, %v)", err, verr)}
	}
	return product.Agreement{Agree: true}
}

// planCheck is the Planner's gate: CheckFiles on the files read, in the engine.
func planCheck(ev product.Evidence) product.Judgment {
	p, err := decodePlanFiles(ev.Payload)
	if err != nil {
		return product.Judgment{Reason: err.Error()}
	}
	files := map[string][]byte{}
	for name, text := range p.Files {
		files[name] = []byte(text)
	}
	refusals := CheckFiles(files)
	return product.Judgment{Passed: len(refusals) == 0, Reason: strings.Join(refusals, "; ")}
}
