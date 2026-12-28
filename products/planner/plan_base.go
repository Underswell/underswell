package planner

import (
	"strings"

	"underswell/internal/product"
	"underswell/products/tdd"
)

// GatePlanBase is the Planner's set gate on the base of its plans (PLANNER-BASE-COPY).
const GatePlanBase = "plan-base"

// PlanBaseGate judges the attempt's start manifest (the base commit's tree, read by the engine before the agent) and
// its plan files: CheckFilesAt with that commit and each path's digest there, so the base of a new plan is the base
// commit's, never the model's copy. A set without both entries fails, naming why.
// open is the open Planner's gate: it also takes open entries, and asks them of every new plan.
func PlanBaseGate(open ...bool) product.SetGate {
	return product.SetGate{Name: GatePlanBase, Judge: func(f product.SetFacts) product.Judgment {
		rec, err := product.One(f.Phase.Records, tdd.KindProtectedTests, tdd.SubjectStartManifest)
		var start tdd.ProtectedTests
		if err == nil {
			start, err = tdd.DecodeManifest(rec.Payload)
		}
		if err == nil {
			rec, err = product.One(f.Phase.Records, KindPlanFiles, SubjectPlanFiles)
		}
		var read PlanFiles
		if err == nil {
			read, err = decodePlanFiles(rec.Payload)
		}
		if err != nil {
			return product.Judgment{Reason: "settled set: " + err.Error()}
		}
		tree := make(map[string]string, len(start.Entries))
		for _, e := range start.Entries {
			tree[e.Path] = e.ContentDigest
		}
		files := make(map[string][]byte, len(read.Files))
		for name, text := range read.Files {
			files[name] = []byte(text)
		}
		refusals := CheckFilesAt(files, start.Commit, tree, open...)
		if len(open) != 0 {
			refusals = append(refusals, closedEntries(files, tree)...)
		}
		if len(refusals) != 0 {
			return product.Judgment{Reason: strings.Join(refusals, "; ")}
		}
		return product.Judgment{Passed: true, Reason: testsNotice(read.Files, tree)}
	}}
}
