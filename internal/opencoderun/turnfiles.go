package opencoderun

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"underswell/internal/models"
)

// The two files of one turn: the server writes them in the identity's private /tmp with only that
// turn's model. The image's files are left for the login.
const (
	TurnDir         = "/tmp/uw-opencode"
	TurnConfigPath  = TurnDir + "/config.json"
	TurnCatalogPath = TurnDir + "/models.json"
)

// TurnCatalog is the bytes of TurnCatalogPath: OpenCode's provider with model alone. The ladder's model
// keeps its measured entry; another has 128k context and 16k output, and a claude-* one Anthropic's wire.
func TurnCatalog(model string) ([]byte, error) {
	if err := models.ValidateName("opencode", model); err != nil {
		return nil, err
	}
	id := strings.TrimPrefix(model, "opencode/")
	entry := catalogEntry()
	if model != models.OpenCodeLadder()[0] {
		entry = map[string]any{"id": id, "name": id, "release_date": "2026-01-01", "attachment": false,
			"reasoning": false, "temperature": false, "tool_call": true,
			"modalities": map[string]any{"input": []any{"text"}, "output": []any{"text"}},
			"limit":      map[string]any{"context": 128000, "output": 16000}}
		if strings.HasPrefix(id, "claude-") {
			entry["provider"] = catalogEntry()["provider"]
		}
	}
	b, err := json.MarshalIndent(map[string]any{"opencode": map[string]any{
		"id": "opencode", "name": "OpenCode", "env": []any{"OPENCODE_API_KEY"},
		"npm": "@ai-sdk/openai-compatible", "api": "https://opencode.ai/inference/openai/v1",
		"models": map[string]any{id: entry},
	}}, "", "  ")
	return append(b, 10), err
}

// CheckTurnCatalog refuses a catalog that is not exactly TurnCatalog of model: another name, another
// address, a second model or provider.
func CheckTurnCatalog(raw []byte, model string) error {
	want, err := TurnCatalog(model)
	if err != nil {
		return err
	}
	a, errA := canonical(raw)
	b, errB := canonical(want)
	if errA != nil || errB != nil || !bytes.Equal(a, b) {
		return fmt.Errorf("the turn's catalog is not the one of %s", model)
	}
	return nil
}

func canonical(raw []byte) ([]byte, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
