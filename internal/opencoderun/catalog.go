package opencoderun

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"underswell/internal/models"
)

// catalogEntry is the measured entry of the ladder's model: the pinned 1.19.6 bundle's and, identical,
// the live catalog's of 2026-12-13 (phase B), with Anthropic's Messages wire on OpenCode's inference
// host. It is the whole catalog the CLI may resolve a model from (OPENCODE_MODELS_PATH, no fetch), so
// neither a title, summary or compaction call nor a typo can reach another model.
func catalogEntry() map[string]any {
	return map[string]any{
		"id":                "claude-sonnet-5-5",
		"name":              "Claude Sonnet 5.5",
		"family":            "claude-sonnet",
		"attachment":        true,
		"reasoning":         true,
		"reasoning_options": []any{map[string]any{"type": "effort", "values": []any{"low", "medium", "high", "xhigh", "max"}}},
		"tool_call":         true,
		"temperature":       false,
		"knowledge":         "2026-06",
		"release_date":      "2026-09-28",
		"last_updated":      "2026-09-28",
		"modalities":        map[string]any{"input": []any{"text", "image", "pdf"}, "output": []any{"text"}},
		"open_weights":      false,
		"limit":             map[string]any{"context": 1000000, "output": 128000},
		"provider":          map[string]any{"npm": "@ai-sdk/anthropic", "api": "https://opencode.ai/inference/anthropic/v1"},
		"cost":              map[string]any{"input": 2, "output": 10, "cache_read": 0.1, "cache_write": 2.5},
	}
}

// Catalog is the bytes of CatalogPath: OpenCode's own provider with exactly the ladder's model,
// indented JSON with sorted keys and one newline at the end. images/identity/opencode-models.json is
// exactly Catalog (pinned in this package).
func Catalog() ([]byte, error) {
	cat := map[string]any{"opencode": map[string]any{
		"id":     "opencode",
		"name":   "OpenCode",
		"env":    []any{"OPENCODE_API_KEY"},
		"npm":    "@ai-sdk/openai-compatible",
		"api":    "https://opencode.ai/inference/openai/v1",
		"doc":    "https://opencode.ai/v2/docs/console/models/",
		"models": map[string]any{"claude-sonnet-5-5": catalogEntry()},
	}}
	b, err := json.MarshalIndent(cat, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := CheckCatalog(b); err != nil {
		return nil, err
	}
	return append(b, 10), nil
}

// CheckCatalog refuses a catalog that is not one provider, "opencode", with exactly the ladder's
// models (by key and by id), each on OpenCode's own host only: no other provider or model, no alias
// or "latest" name, no other host to send a prompt to.
func CheckCatalog(raw []byte) error {
	var cat map[string]struct {
		ID     string                    `json:"id"`
		API    string                    `json:"api"`
		Models map[string]map[string]any `json:"models"`
	}
	if err := json.Unmarshal(raw, &cat); err != nil {
		return fmt.Errorf("the catalog is not a JSON object of providers: %w", err)
	}
	if len(cat) != 1 {
		return fmt.Errorf("the catalog has %d providers, want only opencode", len(cat))
	}
	p, ok := cat["opencode"]
	if !ok || p.ID != "opencode" {
		return fmt.Errorf("the catalog's provider is not opencode")
	}
	if err := openCodeHost(p.API); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, id := range models.OpenCodeLadder() {
		want[strings.TrimPrefix(id, "opencode/")] = true
	}
	if len(p.Models) != len(want) {
		return fmt.Errorf("the catalog has %d models, the ladder %d", len(p.Models), len(want))
	}
	for key, m := range p.Models {
		id, _ := m["id"].(string)
		if !want[key] || id != key {
			return fmt.Errorf("the catalog's model %q (id %q) is not on the ladder", key, id)
		}
		if err := models.ValidateOpenCode("opencode/" + id); err != nil {
			return err
		}
		if s, _ := m["status"].(string); s != "" {
			return fmt.Errorf("the catalog's model %q has status %q", key, s)
		}
		if prov, ok := m["provider"].(map[string]any); ok {
			api, _ := prov["api"].(string)
			if err := openCodeHost(api); err != nil {
				return err
			}
		}
	}
	return nil
}

// openCodeHost refuses an API URL that is not https on opencode.ai, the one allowlisted host.
func openCodeHost(api string) error {
	u, err := url.Parse(api)
	if err != nil || u.Scheme != "https" || u.Host != "opencode.ai" {
		return fmt.Errorf("the catalog's API %q is not https://opencode.ai", api)
	}
	return nil
}
