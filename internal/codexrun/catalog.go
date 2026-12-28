package codexrun

import (
	"encoding/json"
	"fmt"
	"slices"

	"underswell/internal/models"
)

// strippedFields are the catalog fields that give a model a native tool (a measured list): without
// them the CLI offers no shell, patch, search, code-mode or multi-agent tool. availability_nux is a
// UI notice, dropped because on 0.167.0 one names a model that was forbidden before.
var strippedFields = []string{"apply_patch_tool_type", "tool_mode", "web_search_tool_type", "multi_agent_version",
	"multi_agent_reasoning_effort", "availability_nux"}

// strippedValues are the values that turn the remaining tool switches off, and cut the
// upgrade route to another model.
func strippedValues() map[string]any {
	return map[string]any{
		"shell_type":                        "disabled",
		"supports_search_tool":              false,
		"experimental_supported_tools":      []any{},
		"node_repl_disabled":                true,
		"include_skills_usage_instructions": false,
		"include_plugin_usage_instructions": false,
		"include_apps_usage_instructions":   false,
		"upgrade":                           nil,
	}
}

// Catalog writes the catalog the identity image carries at CatalogPath: only the named entries of
// the pinned CLI's bundled catalog, in the order given, each with its tool fields stripped. Every
// slug must be a proposed model present in the bundle.
func Catalog(bundled []byte, slugs []string) ([]byte, error) {
	var in struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(bundled, &in); err != nil {
		return nil, fmt.Errorf("the bundled catalog is not JSON: %w", err)
	}
	if len(slugs) == 0 {
		return nil, fmt.Errorf("no model named for the catalog")
	}
	var out []map[string]any
	for i, slug := range slugs {
		if err := models.ValidateCodexProduct(slug); err != nil {
			return nil, err
		}
		if slices.Contains(slugs[:i], slug) {
			return nil, fmt.Errorf("model %q is named twice", slug)
		}
		j := slices.IndexFunc(in.Models, func(m map[string]any) bool { return m["slug"] == slug })
		if j < 0 {
			return nil, fmt.Errorf("model %q is not in the bundled catalog", slug)
		}
		m := map[string]any{}
		for k, v := range in.Models[j] {
			if !slices.Contains(strippedFields, k) {
				m[k] = v
			}
		}
		for k, v := range strippedValues() {
			m[k] = v
		}
		out = append(out, m)
	}
	return json.MarshalIndent(map[string]any{"models": out}, "", " ")
}
