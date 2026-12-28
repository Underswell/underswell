package codexrun

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/bridgetools"
)

// inertTools are the four native tools the removal vector leaves (B1 measurement, as in
// the old Phase F): request_user_input answers "unavailable" at once in exec mode, and
// the three MCP-resource tools reach only the bridge, which answers "method not found".
var inertTools = []string{"list_mcp_resource_templates", "list_mcp_resources", "read_mcp_resource", "request_user_input"}

// AllowedTools is the exact tool allowlist, sorted: the four inert tools and the bridge's inventory
// under the bridge prefix.
func AllowedTools() []string {
	out := append(append([]string{}, inertTools...), bridgetools.ExpectedInitTools()...)
	slices.Sort(out)
	return out
}

type tool struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Tools []tool `json:"tools"`
}

// names flattens tools: a namespace's tools are "<namespace>__<name>", except the
// "functions" namespace, whose tools keep their bare name; a hosted tool with no name is
// named by its type.
func names(tools []tool, ns string, out []string) []string {
	for _, t := range tools {
		if t.Type == "namespace" {
			inner := t.Name
			if inner == "functions" {
				inner = ""
			}
			out = names(t.Tools, inner, out)
			continue
		}
		name := t.Name
		if name == "" {
			name = t.Type
		}
		if ns != "" {
			name = ns + "__" + name
		}
		out = append(out, name)
	}
	return out
}

// OfferedTools returns, sorted, every tool one Responses request offers the model: the
// body's tools array and the tools of every additional_tools input item (the responses-lite
// encoding).
func OfferedTools(body []byte) ([]string, error) {
	var req struct {
		Tools []tool `json:"tools"`
		Input []struct {
			Type  string `json:"type"`
			Tools []tool `json:"tools"`
		} `json:"input"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("the request is not a JSON object: %w", err)
	}
	out := names(req.Tools, "", nil)
	for _, item := range req.Input {
		if item.Type == "additional_tools" {
			out = names(item.Tools, "", out)
		}
	}
	slices.Sort(out)
	return out, nil
}

// CheckOffered fails unless offered is exactly AllowedTools, naming each extra and each
// missing tool.
func CheckOffered(offered []string) error {
	allowed := AllowedTools()
	var extra, missing []string
	for _, n := range offered {
		if !slices.Contains(allowed, n) {
			extra = append(extra, n)
		}
	}
	for _, n := range allowed {
		if !slices.Contains(offered, n) {
			missing = append(missing, n)
		}
	}
	if len(extra)+len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("offered tools differ from the allowlist: extra %s, missing %s",
		strings.Join(extra, ","), strings.Join(missing, ","))
}
