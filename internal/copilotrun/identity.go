package copilotrun

const (
	// WorkDir is where the program is started, with nothing in it.
	WorkDir = "/home/agent/work"
	// TokenPath is the serving token in the session volume; only the launcher reads it.
	TokenPath = "/session/copilot/token"
	// The setup's marker lines on stderr.
	MarkerVersion = "uw-copilot-version: "
	MarkerToken   = "uw-copilot-token: "
)

// Vector is what the engine starts in an identity: the launcher, never the program itself.
func Vector(launch, model string) ([]string, error) {
	if _, err := Argv(launch, model); err != nil {
		return nil, err
	}
	return []string{"/usr/local/bin/uw-bridge", "--copilot", launch, model}, nil
}

// SetupScript records the program's version and whether a token is there, before the launch.
func SetupScript() string {
	return `v=$(COPILOT_CACHE_HOME=/opt/copilot-cache COPILOT_AUTO_UPDATE=false copilot --version) || { echo 'uw: copilot --version failed' >&2; exit 125; }
printf '` + MarkerVersion + `%s\n' "$(printf '%s' "$v" | grep -o '[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*' | head -n 1)" >&2
if [ -s ` + TokenPath + ` ]; then k=present; else k=absent; fi
printf '` + MarkerToken + `%s\n' "$k" >&2
`
}
