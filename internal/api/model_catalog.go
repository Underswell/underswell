package api

import (
	"slices"

	"underswell/internal/models"
	"underswell/internal/storage"
)

// The model catalog of every runtime the model assignment validates: the models of the list's rows that may be chosen,
// the ordered defaults (the runtime's ladder, those of it among the models) and the efforts an entry of that runtime
// may store. A runtime this installation does not run is listed with configured false, never left out: the console says
// it is unavailable here.

// CatalogRuntime is one runtime of the catalog.
type CatalogRuntime struct {
	Runtime        string
	Models, Ladder []string
	Efforts        []string // "" is the CLI's own default (no effort flag)
}

// ModelCatalog is the catalog of a new installation: the ready rows are these names.
func ModelCatalog() []CatalogRuntime {
	var rows []storage.ModelRow
	for i, names := range [][]string{models.Allowed(), models.CodexProposed(), models.OpenCodeLadder(), models.CopilotLadder()} {
		for _, n := range names {
			rows = append(rows, storage.ModelRow{Runtime: []string{"claude", "codex", "opencode", "copilot"}[i], Name: n})
		}
	}
	return catalogOf(rows)
}

// effortWords are the efforts the catalog asks the validator about: the empty one and the measured Claude list.
func effortWords() []string { return append([]string{""}, models.ClaudeEfforts()...) }

// acceptedEfforts is each of effortWords that models.ValidateEntry accepts for an entry of runtime and model.
func acceptedEfforts(runtime, model string) []string {
	out := []string{}
	for _, e := range effortWords() {
		if models.ValidateEntry(models.Entry{Runtime: runtime, Product: "p", Role: "r", Model: model, Effort: e}) == nil {
			out = append(out, e)
		}
	}
	return out
}

// catalogJSON is the catalog of rows with, per runtime, whether this installation runs it (configured: one of runtimes, the
// runtimes an assignment entry may name). A runtime with no default has "" for it. signedIn, when not nil, adds connected: whether the runtime has a sign-in
// record; a connected runtime that is not configured is connected and not used.
func catalogJSON(rows []storage.ModelRow, runtimes, signedIn []string) map[string]any {
	list := []map[string]any{}
	for _, c := range catalogOf(rows) {
		one := map[string]any{"runtime": c.Runtime, "configured": slices.Contains(runtimes, c.Runtime),
			"models": c.Models, "ladder": c.Ladder, "default": append(c.Ladder, "")[0], "efforts": c.Efforts}
		if signedIn != nil {
			one["connected"] = slices.Contains(signedIn, c.Runtime)
		}
		list = append(list, one)
	}
	return map[string]any{"runtimes": list}
}
