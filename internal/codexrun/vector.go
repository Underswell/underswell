// Package codexrun is the launch of the product's Codex CLI in the identity container: the removal
// vector that leaves the model only the bridge's tools and four inert ones, the stripped model
// catalog, and the check of what a request offers. It carries no provider override (55-10): the
// offline proof adds one only in its test.
package codexrun

import (
	"fmt"
	"strings"

	"underswell/internal/bridgetools"
	"underswell/internal/models"
)

const (
	// PinnedVersion is the Codex version of images/codex.pin on which the vector, the catalog
	// stripping and AllowedTools were measured.
	PinnedVersion = "0.174.0"
	// WorkDir is the CLI's working directory in the identity container: an empty
	// directory on the home tmpfs. The repository is never here; it is in the sandbox.
	WorkDir = "/home/agent/work"
	// CatalogPath is the root-owned stripped catalog the identity image carries.
	CatalogPath = "/etc/uw/codex-catalog.json"
	// BridgePath and SockPath are the bridge shim and the attempt's socket.
	BridgePath = "/usr/local/bin/uw-bridge"
	SockPath   = "/run/uw/mcp.sock"
	// BridgeOnlySentence is the one instruction sentence of the vector.
	BridgeOnlySentence = "The repository is changed only through the bridge's tools write_file, replace_text and commit."
)

// disabledFeatures are the features that offer a native tool or a path out.
var disabledFeatures = []string{"shell_tool", "unified_exec", "multi_agent", "goals", "view_image", "hooks", "plugins",
	"apps", "remote_plugin", "plugin_discovery_prefetch", "tool_suggest", "skill_search",
	"skill_mcp_dependency_install", "browser_use", "browser_use_external", "computer_use", "image_generation",
	"in_app_browser", "in_app_local_automation", "sleep_tool", "workspace_dependencies", "daemon_auto_start",
	"code_mode_host"}

func tomlStrings(list []string) string {
	q := make([]string, len(list))
	for i, s := range list {
		q[i] = `"` + s + `"`
	}
	return "[" + strings.Join(q, ",") + "]"
}

// DefaultEffort is the reasoning effort the vector asks of a model: medium for gpt-6.1-sol, production's default, and
// gpt-6.2-sol; high for every other model, the effort of the measured luna proofs, until a measurement of that model
// gives another. It is the effort of an attempt opened with no selection.
func DefaultEffort(model string) string {
	if model == "gpt-6.1-sol" || model == "gpt-6.2-sol" {
		return "medium"
	}
	return "high"
}

// Vector returns the codex exec command for one model at its DefaultEffort; the prompt comes on stdin.
func Vector(model string) ([]string, error) { return VectorAt(model, DefaultEffort(model)) }

// OpenSentence is the instruction sentence of an open attempt's vector.
const OpenSentence = "The project is at /project: run commands there with the bridge's tool run, and change files with write_file, replace_text or run."

// OpenVectorAt is VectorAt for an open attempt: the bridge's open list, and the sentence that says it.
func OpenVectorAt(model, effort string) ([]string, error) {
	return vectorAt(model, effort, OpenSentence, `"`+SockPath+`","--open"`, true)
}

// VectorAt is Vector at an assignment entry's effort, medium or high (models.ValidateEntry's list); any
// other effort is refused, never replaced.
func VectorAt(model, effort string) ([]string, error) {
	return vectorAt(model, effort, BridgeOnlySentence, `"`+SockPath+`"`, false)
}

func vectorAt(model, effort, sentence, bridgeArgs string, openTools bool) ([]string, error) {
	if err := models.ValidateName("codex", model); err != nil {
		return nil, err
	}
	if effort != "medium" && effort != "high" {
		return nil, fmt.Errorf("the reasoning effort %q is not medium or high", effort)
	}
	v := []string{"codex", "exec", "--json", "--ephemeral", "--skip-git-repo-check", "--strict-config",
		"--ignore-user-config", "--ignore-rules", "-C", WorkDir, "-m", model}
	for _, f := range disabledFeatures {
		v = append(v, "--disable", f)
	}
	for _, c := range []string{
		`model_catalog_json="` + catalogFor(model) + `"`,
		`web_search="disabled"`,
		"analytics.enabled=false",
		"feedback.enabled=false",
		"check_for_update_on_startup=false",
		// No AGENTS.md of the working directory and no skill listing in the prompt.
		"project_doc_max_bytes=0",
		"skills.include_instructions=false",
		// No permissions block, whose read-only text is about the CLI's own commands and is false for the
		// bridge; one sentence says how the repository changes. The sandbox profile stays the CLI's default,
		// read-only.
		"include_permissions_instructions=false",
		`developer_instructions="` + sentence + `"`,
		// The key is on main: luna's catalog default is medium. The effort is per model.
		"model_reasoning_effort=" + effort,
		`mcp_servers.bridge.command="` + BridgePath + `"`,
		`mcp_servers.bridge.args=[` + bridgeArgs + `]`,
		`mcp_servers.bridge.default_tools_approval_mode="approve"`,
		"mcp_servers.bridge.enabled_tools=" + tomlStrings(bridgetools.NamesFor(openTools)),
	} {
		v = append(v, "-c", c)
	}
	return append(v, "-"), nil
}
