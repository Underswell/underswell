// Package opencoderun is the launch of the OpenCode CLI in the identity container (route R-D; the
// fixed launch; measured offline in phase B, finding docs/findings/2026-12-13-opencode-phase-b.md):
// the one fixed vector and environment and their refusals, the root-owned configuration and
// one-model catalog the image carries, the setup record the identity writes before the CLI starts,
// and the watch of the CLI's JSON event stream. It carries no provider override: no key, no base
// URL.
package opencoderun

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/models"
)

const (
	// PinnedVersion is the OpenCode version of images/opencode.pin (kept) on which the vector, the
	// configuration and the watch were measured.
	PinnedVersion = "1.19.6"
	// WorkDir is the CLI's working directory in the identity container: an empty directory on the
	// home tmpfs. The repository is never here; it is in the sandbox.
	WorkDir = "/home/agent/work"
	// ConfigPath, CatalogPath and XDGConfigHome are the root-owned files the identity image carries:
	// the configuration, the one-model catalog and the read-only global configuration directory
	// whose opencode/ holds only the CLI's own .gitignore (phase B F8: no plugin install).
	ConfigPath    = "/etc/uw/opencode.json"
	CatalogPath   = "/etc/uw/opencode-models.json"
	XDGConfigHome = "/etc/uw/opencode-xdg"
	// SessionDir is where the identity mounts the session volume, read-only; KeyFile is the file
	// the owner's login wrote there (opencode auth login with XDG_DATA_HOME=/session). Underswell
	// never reads it: the setup only checks that it is there, and the CLI reads it through DataLink.
	SessionDir = "/session"
	KeyFile    = SessionDir + "/opencode/auth.json"
	DataLink   = "/home/agent/.local/share/opencode/auth.json" // the setup's link, with HOME=/home/agent
	// BridgePath and SockPath are the bridge shim and the attempt's socket.
	BridgePath = "/usr/local/bin/uw-bridge"
	SockPath   = "/run/uw/mcp.sock"
)

// OpenConfigPath is the configuration of an open project's run.
const OpenConfigPath = "/etc/uw/opencode-open.json"

// Vector is the one OpenCode command line: JSON events, the run's model, and a fixed title, so the
// CLI sends no title request. The prompt comes on stdin.
func Vector(model string) ([]string, error) {
	if err := models.ValidateName("opencode", model); err != nil {
		return nil, err
	}
	return []string{"opencode", "run", "--format", "json", "--model", model, "--title", "uw"}, nil
}

// refusedFlags are the run flags that would give the model a way out, another session, another
// agent or effort, or a file: each is refused by name.
var refusedFlags = []string{"--auto", "--yolo", "--dangerously-skip-permissions", "--attach", "--port", "--share",
	"-c", "--continue", "-s", "--session", "--fork", "--agent", "--variant", "--thinking", "-f", "--file",
	"--dir", "--pure", "--print-logs", "--log-level", "-m"}

// CheckVector refuses a command line that is not exactly the fixed vector of a ladder model, and
// names the reason when it can: a refused flag, a model off the ladder, a second model, a message
// in argv (the prompt comes only on stdin).
func CheckVector(v []string) error {
	if len(v) < 2 || v[0] != "opencode" || v[1] != "run" {
		return errors.New("the vector must be opencode run with the prompt on stdin")
	}
	var found []string
	for i, w := range v[2:] {
		name, _, _ := strings.Cut(w, "=")
		if slices.Contains(refusedFlags, name) {
			return fmt.Errorf("the vector passes %s, which the fixed launch refuses", name)
		}
		if strings.HasPrefix(w, "-m") && w != "-m" || strings.HasPrefix(w, "--model=") {
			return fmt.Errorf("the vector sets a model with %q; the fixed launch uses --model <model>", w)
		}
		if w == "--model" {
			if i+3 >= len(v) {
				return errors.New("the vector ends with --model")
			}
			found = append(found, v[i+3])
		}
	}
	if len(found) != 1 {
		return fmt.Errorf("the vector must name exactly one model with --model, it names %d", len(found))
	}
	want, err := Vector(found[0])
	if err != nil {
		return err
	}
	if !slices.Equal(v, want) {
		return fmt.Errorf("the vector is not the fixed launch %q", want)
	}
	return nil
}

// Env is the CLI's own environment beyond HOME, the proxy and TERM: the root-owned configuration,
// the one-model catalog with no fetch, the read-only global configuration directory, and seven
// defence switches (measured harmless in phase B).
func Env() []string {
	return []string{
		"OPENCODE_CONFIG=" + ConfigPath,
		"OPENCODE_MODELS_PATH=" + CatalogPath,
		"OPENCODE_DISABLE_MODELS_FETCH=1",
		"XDG_CONFIG_HOME=" + XDGConfigHome,
		"OPENCODE_PURE=1",
		"OPENCODE_DISABLE_DEFAULT_PLUGINS=1",
		"OPENCODE_DISABLE_AUTOUPDATE=1",
		"OPENCODE_DISABLE_LSP_DOWNLOAD=1",
		"OPENCODE_DISABLE_EXTERNAL_SKILLS=1",
		"OPENCODE_DISABLE_CLAUDE_CODE=1",
		"OPENCODE_DISABLE_PROJECT_CONFIG=1",
	}
}

// refusedEnv are the variables that would carry a key, a configuration or permission beside the fixed
// files, another catalog source, or a server password: never set.
var refusedEnv = []string{"OPENCODE_API_KEY", "OPENCODE_AUTH_CONTENT", "OPENCODE_CONFIG_CONTENT", "OPENCODE_MODELS_URL",
	"OPENCODE_PERMISSION", "OPENCODE_SERVER_PASSWORD", "OPENCODE_CONFIG_DIR", "XDG_DATA_HOME"}

// CheckEnv refuses an environment that is not exactly Env, in any order: a refused variable by name,
// any other OPENCODE_ or XDG_ variable, a changed value, a missing one, or one given twice.
func CheckEnv(env []string) error { return checkEnv(env, Env()) }

// CheckTurnEnv is CheckEnv for a turn: TurnEnv.
func CheckTurnEnv(env []string) error { return checkEnv(env, TurnEnv()) }

func checkEnv(env, want []string) error {
	seen := map[string]bool{}
	for _, kv := range env {
		name, _, ok := strings.Cut(kv, "=")
		switch {
		case !ok || name == "":
			return fmt.Errorf("the environment entry %q is not NAME=VALUE", kv)
		case slices.Contains(refusedEnv, name):
			return fmt.Errorf("the environment sets %s, which the fixed launch refuses", name)
		case seen[name]:
			return fmt.Errorf("the environment sets %s twice", name)
		case !slices.Contains(want, kv):
			return fmt.Errorf("the environment entry %s is not one of the fixed launch", name)
		}
		seen[name] = true
	}
	if len(seen) != len(want) {
		return fmt.Errorf("the environment has %d of the %d fixed entries", len(seen), len(want))
	}
	return nil
}
