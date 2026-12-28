package api

import "underswell/internal/models"

// The approved model catalog of every runtime the model assignment validates, read from internal/models: the
// selectable models, the ordered defaults (the runtime's ladder) and the efforts an entry of that runtime may store.
// A runtime this installation does not run is listed with configured false, never left out: the console says it is
// unavailable here.

// CatalogRuntime is one runtime of the catalog.
type CatalogRuntime struct {
	Runtime        string
	Models, Ladder []string
	Efforts        []string // "" is the CLI's own default (no effort flag)
}

// ModelCatalog is the catalog in the order the console offers the runtimes. Each list comes from the models
// package; the efforts are those models.ValidateEntry accepts for the runtime's first model.
func ModelCatalog() []CatalogRuntime {
	out := []CatalogRuntime{
		{Runtime: "claude", Models: models.Allowed(), Ladder: models.Allowed()},
		{Runtime: "codex", Models: models.CodexProposed(), Ladder: models.CodexLadder()},
		{Runtime: "opencode", Models: models.OpenCodeLadder(), Ladder: models.OpenCodeLadder()},
	}
	for i := range out {
		out[i].Efforts = acceptedEfforts(out[i].Runtime, out[i].Models[0])
	}
	return out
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

// catalogJSON is the catalog with, per runtime, whether this installation runs it (configured: one of runtimes, the
// runtimes an assignment entry may name).
func catalogJSON(runtimes []string) map[string]any {
	list := []map[string]any{}
	for _, c := range ModelCatalog() {
		configured := false
		for _, r := range runtimes {
			configured = configured || r == c.Runtime
		}
		list = append(list, map[string]any{"runtime": c.Runtime, "configured": configured, "models": c.Models,
			"ladder": c.Ladder, "default": c.Ladder[0], "efforts": c.Efforts})
	}
	return map[string]any{"runtimes": list}
}
