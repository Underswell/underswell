package copilotrun

import "underswell/internal/bridgetools"

// Env is the program's whole environment. The switch that writes the conversation into the
// telemetry is left out: the answering model is told without it.
func Env(proxy, token string) []string {
	return []string{
		"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/home/agent", "TERM=dumb",
		"COPILOT_HOME=/home/agent/.copilot", "COPILOT_CACHE_HOME=/opt/copilot-cache", "COPILOT_AUTO_UPDATE=false",
		"COPILOT_OTEL_FILE_EXPORTER_PATH=" + OtelPath,
		"HTTPS_PROXY=" + proxy, "HTTP_PROXY=" + proxy, "NO_PROXY=127.0.0.1,localhost",
		"COPILOT_GITHUB_TOKEN=" + token,
	}
}

// ServerFile is the one server the program is given: the bridge, with an empty environment.
func ServerFile(open bool) []byte {
	last := ""
	if open {
		last = `,"--open"`
	}
	return []byte(`{"mcpServers":{"` + bridgetools.ServerName + `":{"type":"local","command":"/usr/bin/env",` +
		`"args":["-i","/usr/local/bin/uw-bridge","/run/uw/mcp.sock"` + last + `],"tools":["*"]}}}` + "\n")
}
