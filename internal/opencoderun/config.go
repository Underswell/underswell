package opencoderun

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/bridgetools"
	"underswell/internal/models"
)

// BridgeServer is the one MCP server of the configuration. The CLI names an MCP tool
// "<server>_<tool>", each part with every character outside [a-zA-Z0-9_-] replaced by "_" (read in
// the pinned bundle; measured by the offline proof in the real topology), so the bridge's tools are
// bridge_write_file and so on, and BridgePattern names all of them.
const (
	BridgeServer  = bridgetools.ServerName
	BridgePattern = BridgeServer + "_*"
)

// BridgeToolNames are the bridge's tools as the CLI names them, in the inventory's order.
func BridgeToolNames() []string {
	var out []string
	for _, n := range bridgetools.Names() {
		out = append(out, BridgeServer+"_"+n)
	}
	return out
}

// IsBridgeTool says whether name is exactly one of BridgeToolNames.
func IsBridgeTool(name string) bool { return slices.Contains(BridgeToolNames(), name) }

// config is the configuration for model: the model and the small (title, summary) model are the
// run's; only OpenCode's own provider is enabled; no update and no sharing; every native tool off
// and denied, only the bridge's on and allowed; the bridge as the one MCP server; no plugin; and no
// provider section, so no key and no base URL is ever in it.
func config(model string) map[string]any {
	return map[string]any{
		"model":             model,
		"small_model":       model,
		"enabled_providers": []any{"opencode"},
		"autoupdate":        false,
		"share":             "disabled",
		"tools":             map[string]any{"*": false, BridgePattern: true},
		"permission":        map[string]any{"*": "deny", BridgePattern: "allow"},
		"mcp": map[string]any{BridgeServer: map[string]any{
			"type": "local", "command": []any{BridgePath, SockPath}, "enabled": true,
		}},
		"plugin": []any{},
	}
}

// openConfig is config with the bridge started with --open: it then relays the open list.
func openConfig(model string) map[string]any {
	c := config(model)
	server := c["mcp"].(map[string]any)[BridgeServer].(map[string]any)
	server["command"] = []any{BridgePath, SockPath, "--open"}
	return c
}

// OpenConfig is the bytes of OpenConfigPath, as Config is of ConfigPath.
func OpenConfig(model string) ([]byte, error) { return encode(model, openConfig) }

// Config is the bytes of ConfigPath for a ladder model: indented JSON, keys sorted, one newline at
// the end. images/identity/opencode.json is exactly Config of the ladder's first model (pinned in this package).
func Config(model string) ([]byte, error) { return encode(model, config) }

func encode(model string, of func(string) map[string]any) ([]byte, error) {
	if err := models.ValidateName("opencode", model); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(of(model), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, 10), nil
}

// effectiveExtra are the keys `opencode debug config` adds to the configuration it read (measured on
// 1.19.6): each must hold exactly its empty value, or any string for "$schema" and "username".
func effectiveExtra(key string, v any) bool {
	switch key {
	case "$schema", "username":
		_, ok := v.(string)
		return ok
	case "agent", "mode", "command":
		m, ok := v.(map[string]any)
		return ok && len(m) == 0
	}
	return false
}

// CheckEffectiveConfig checks the CLI's effective configuration, as `opencode debug config` printed it
// before the run (it would print a key as "***"): every key of Config for model with its exact value,
// the keys the CLI adds only empty, and nothing else, so no provider section, key or base URL.
func CheckEffectiveConfig(raw []byte, model string) error {
	return checkEffective(raw, model, Config)
}

func checkEffective(raw []byte, model string, fixed func(string) ([]byte, error)) error {
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil || got == nil {
		return fmt.Errorf("the effective configuration is not a JSON object")
	}
	var want map[string]any
	b, err := fixed(model)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &want); err != nil {
		return err
	}
	var problems []string
	for k, w := range want {
		g, ok := got[k]
		if !ok {
			problems = append(problems, k+" is missing")
			continue
		}
		gb, _ := json.Marshal(g)
		wb, _ := json.Marshal(w)
		if string(gb) != string(wb) {
			problems = append(problems, fmt.Sprintf("%s is %s, want %s", k, cut(string(gb)), wb))
		}
	}
	for k, g := range got {
		if _, ok := want[k]; !ok && !effectiveExtra(k, g) {
			problems = append(problems, k+" is not part of the fixed configuration")
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return fmt.Errorf("the effective configuration departs from the fixed one: %s", strings.Join(problems, "; "))
	}
	return nil
}

func cut(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}
