package codexrun

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// CheckMCPConfig checks the CLI's effective MCP configuration, the output of `codex mcp list
// --json` with the run's own settings: exactly one server, the bridge shim on the attempt's socket
// over stdio, as measured on the pinned 0.167.0.
func CheckMCPConfig(list []byte) error { return checkMCP(list, SockPath) }

// CheckOpenMCPConfig is CheckMCPConfig for an open attempt, whose bridge also has --open.
func CheckOpenMCPConfig(list []byte) error { return checkMCP(list, SockPath, "--open") }

func checkMCP(list []byte, args ...any) error {
	var got any
	if err := json.Unmarshal(list, &got); err != nil {
		return fmt.Errorf("the MCP configuration is not JSON: %w", err)
	}
	want := []any{map[string]any{
		"name": "bridge", "enabled": true, "disabled_reason": nil,
		"transport": map[string]any{"type": "stdio", "command": BridgePath, "args": args,
			"env": nil, "env_vars": []any{}, "cwd": nil},
		"startup_timeout_sec": nil, "tool_timeout_sec": nil, "auth_status": "unsupported",
	}}
	if !reflect.DeepEqual(got, want) {
		return errors.New("the effective MCP configuration is not exactly the bridge: " + truncate(string(list)))
	}
	return nil
}

// MCPListVector is `codex mcp list --json` with every -c and --disable setting of the run's
// vector, in order: the listing sees the configuration the run sees.
func MCPListVector(vector []string) []string {
	out := []string{"codex", "mcp", "list", "--json"}
	for i := 0; i+1 < len(vector); i++ {
		if vector[i] == "-c" || vector[i] == "--disable" {
			out = append(out, vector[i], vector[i+1])
			i++
		}
	}
	return out
}
