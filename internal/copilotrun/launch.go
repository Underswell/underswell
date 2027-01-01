// Package copilotrun is the launch and the reading of the GitHub Copilot CLI. Nothing in the
// product reaches it yet: the name is in no provider table.
package copilotrun

import (
	"errors"
	"regexp"
	"strings"

	"underswell/internal/bridgetools"
)

// PinnedVersion is the version the launch was measured on.
const PinnedVersion = "1.0.129"

const (
	ServerPath     = "/etc/uw/copilot-mcp.json"
	OpenServerPath = "/etc/uw/copilot-mcp-open.json"
	UsagePath      = "/tmp/out/usage.json"
	OtelPath       = "/tmp/out/otel.jsonl"
)

var modelName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,63}$`)

// Argv is the one command line of a launch: task, open or login.
func Argv(launch, model string) ([]string, error) {
	name, ok := strings.CutPrefix(model, "copilot/")
	if !ok || !modelName.MatchString(name) {
		return nil, errors.New("not a Copilot model name")
	}
	v := []string{"copilot", "--output-format", "json", "--stream", "off", "--model", name}
	file := ServerPath
	switch launch {
	case "open":
		file = OpenServerPath
		fallthrough
	case "task":
		var tools []string
		for _, n := range bridgetools.NamesFor(launch == "open") {
			tools = append(tools, bridgetools.ServerName+"-"+n)
		}
		v = append(v, "--available-tools="+strings.Join(tools, ","), "--allow-tool="+bridgetools.ServerName,
			"--additional-mcp-config", "@"+file)
	case "login":
		v = append(v, "--available-tools=")
	default:
		return nil, errors.New("not a launch: task, open or login")
	}
	return append(v, "--disable-builtin-mcps", "--no-ask-user", "--no-custom-instructions", "--no-experimental",
		"--no-auto-update", "--sync-session=off", "--usage-output-file", UsagePath), nil
}
