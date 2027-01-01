package api

import (
	"slices"

	"underswell/internal/models"
	"underswell/internal/storage"
)

// catalogOf is the catalog of rows in the order the console offers the runtimes; the efforts are those
// models.ValidateEntry accepts for the runtime's own first default.
func catalogOf(rows []storage.ModelRow) []CatalogRuntime {
	var out []CatalogRuntime
	for _, d := range []struct {
		runtime string
		ladder  []string
	}{{"claude", models.Allowed()}, {"codex", models.CodexLadder()}, {"opencode", models.OpenCodeLadder()},
		{"copilot", models.CopilotLadder()}} {
		c := CatalogRuntime{Runtime: d.runtime, Models: []string{}, Ladder: []string{}, Efforts: acceptedEfforts(d.runtime, d.ladder[0])}
		for _, r := range rows {
			if r.Runtime == d.runtime {
				c.Models = append(c.Models, r.Name)
			}
		}
		for _, m := range d.ladder {
			if slices.Contains(c.Models, m) {
				c.Ladder = append(c.Ladder, m)
			}
		}
		out = append(out, c)
	}
	return out
}
