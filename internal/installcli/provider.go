package installcli

import "underswell/internal/opencoderun"

// provider is one model provider: its pinned command line, its session volume, and what its
// login and its status check run (scripts/selfhost-claude-login.sh and
// scripts/selfhost-codex-login.sh, whose container this command repeats).
type provider struct {
	Name    string   // claude, codex, opencode or copilot: the runtime's name
	Version string   // the vendor command line's pinned version
	Volume  string   // the session volume, the only place a credential is ever written
	Home    string   // the variable that names the session directory to the command line
	Tmp     string   // the size of the container's /tmp
	Env     []string // the command line's other variables
	Login   []string // the vendor's own sign-in
	Status  []string // the vendor's own status: exit 0 is a usable session
	// NoLogin is what the vendor status prints, alone, when its exit 1 means no login (codex also exits 1 when it cannot load one).
	NoLogin string
	// Allowlist is set only for a provider whose proxy image is not in the release table: the
	// login builds it here from the table's codex proxy with these entries as its /allowlist.
	Allowlist []string
}

// codexSettings keep the credential in a file of the session volume and allow only the
// ChatGPT sign-in, as the reviewed login script does.
var codexSettings = []string{"codex", "-c", "cli_auth_credentials_store=" + double + "file" + double,
	"-c", "forced_login_method=" + double + "chatgpt" + double, "-c", "check_for_update_on_startup=false",
	"-c", "analytics.enabled=false", "-c", "feedback.enabled=false"}

const double = string(rune(34))

var providers = []provider{
	{Name: "claude", Version: claudeVersion, Volume: "uw-claude-session", Home: "CLAUDE_CONFIG_DIR", Tmp: "256m",
		Env: []string{"DISABLE_TELEMETRY=1", "DISABLE_AUTOUPDATER=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
			"ENABLE_CLAUDEAI_MCP_SERVERS=false"},
		Login: []string{"claude", "auth", "login"}, Status: []string{"claude", "auth", "status"}},
	{Name: "codex", Version: codexPin["VERSION"], Volume: "uw-codex-session", Home: "CODEX_HOME", Tmp: "192m",
		Login:  append(append([]string{}, codexSettings...), "login", "--device-auth"),
		Status: append(append([]string{}, codexSettings...), "login", "status"), NoLogin: "Not logged in"},
	// opencode: the key is written by the CLI's own login into XDG_DATA_HOME, and the status only asks that
	// the key file is there, never reads it; its proxy image is built by the login (Allowlist).
	{Name: "opencode", Version: opencodePin["VERSION"], Volume: "uw-opencode-session", Home: "XDG_DATA_HOME", Tmp: "192m",
		Env: append(opencoderun.Env(), proxyEnv...), Login: []string{"opencode", "auth", "login"},
		Status:    []string{"sh", "-c", "[ -s " + opencoderun.KeyFile + " ]"},
		Allowlist: []string{"opencode.ai:443"}},
	// copilot: its sign-in and its check are its own (copilot_connect.go); it has no vendor status.
	copilotVendor,
}

// providerNamed is the provider of a name Parse accepted.
func providerNamed(name string) provider {
	for _, p := range providers {
		if p.Name == name {
			return p
		}
	}
	return provider{}
}

// proxy is the provider's egress proxy image: its allowlist is the provider's two hosts.
func (p provider) proxy(m Images) string {
	if p.Name == "claude" {
		return m.ProxyClaude
	}
	return m.Proxy
}
