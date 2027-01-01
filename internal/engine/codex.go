package engine

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/codexrun"
	"underswell/internal/models"
	"underswell/internal/sandbox"
)

// CodexIdentitySpec is what one Codex identity container needs. Vector is the codexrun vector:
// codexrun.Vector in the product. The offline B1 launch has no session volume; the live B2 launch
// mounts the owner's signed-in uw-codex-session at /session and uses it as CODEX_HOME.
type CodexIdentitySpec struct {
	AttemptID  string
	Image      string
	Network    string
	SockVolume string
	Vector     []string
	Prompt     string
	// Live is the B2 launch: the owner's signed-in session volume at /session.
	Live bool
	// NoProxy is empty in the product. The offline proof names the fake model's
	// container, which it reaches directly on the internal network.
	NoProxy string
	Slot    int // the execution slot: its own session volume when Live (lanes B), 0 is slot 1
}

var noProxyHost = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// CodexIdentityRunArgs starts the attempt's Codex identity container: the same isolation
// flags and topology as the Claude one, the vector run in tmux, the prompt on stdin.
func CodexIdentityRunArgs(s CodexIdentitySpec, check sandbox.MountChecker) ([]string, error) {
	if err := checkCommon(s.AttemptID, s.Image, s.Network); err != nil {
		return nil, err
	}
	if len(s.Vector) < 3 || s.Vector[0] != "codex" || s.Vector[1] != "exec" || s.Vector[len(s.Vector)-1] != "-" {
		return nil, errors.New("the vector must be codex exec with the prompt on stdin")
	}
	if err := vectorModel(s.Vector); err != nil {
		return nil, err
	}
	if strings.TrimSpace(s.Prompt) == "" || strings.ContainsRune(s.Prompt, 0) || len(s.Prompt) > maxPrompt {
		return nil, fmt.Errorf("the prompt must be 1 to %d bytes of text", maxPrompt)
	}
	if s.NoProxy != "" && (!noProxyHost.MatchString(s.NoProxy) || slices.Contains([]string{ProxyAlias}, s.NoProxy)) {
		return nil, fmt.Errorf("NO_PROXY %q is not one plain container name", s.NoProxy)
	}
	if s.Live && s.NoProxy != "" {
		return nil, errors.New("the live launch has no NO_PROXY: it exists only for the offline fake")
	}
	if err := check.Check(sandbox.Mount{Source: s.SockVolume, Target: sandbox.SockDir, Volume: true}); err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--detach", "--name=" + IdentityName(s.AttemptID)},
		agentFlags(s.AttemptID, "identity", "1.0", "1g", "256"),
		[]string{
			"--tmpfs=/tmp:rw,nosuid,nodev,size=192m,uid=10001,gid=10100,mode=0700",
			"--tmpfs=/home/agent:rw,nosuid,nodev,size=64m,uid=10001,gid=10100,mode=0700",
			"--user=" + identityUser,
			"--network=" + s.Network,
			"--volume=" + s.SockVolume + ":" + sandbox.SockDir,
		},
		codexSession(s),
		[]string{
			"--env=HOME=/home/agent",
			"--env=HTTPS_PROXY=" + proxyURL,
			"--env=HTTP_PROXY=" + proxyURL,
			"--env=TERM=xterm",
		},
		[]string{s.Image, "sh", "-c", tmuxScript(codexrun.WorkDir, codexSetup(s.Vector), s.Vector), "sh", s.Prompt},
	), nil
}

// codexSession is the part of the launch that differs between B1 and B2: live, the session volume
// at /session is CODEX_HOME; offline, CODEX_HOME is on the home tmpfs and NO_PROXY may name the
// fake model.
func codexSession(s CodexIdentitySpec) []string {
	if s.Live {
		return []string{"--volume=" + sandbox.SessionVolumeFor(sandbox.CodexSessionVolume, s.Slot) + ":" + sessionDir, "--env=CODEX_HOME=" + sessionDir}
	}
	out := []string{"--env=CODEX_HOME=/home/agent/.codex"}
	if s.NoProxy != "" {
		out = append(out, "--env=NO_PROXY="+s.NoProxy)
	}
	return out
}

// MCPConfigMarker starts the stderr line on which the Codex identity records its effective MCP
// configuration.
const MCPConfigMarker = "uw: effective MCP configuration: "

// codexSetup makes CODEX_HOME and refuses to start the CLI when CODEX_HOME holds an instruction file: the CLI
// puts AGENTS.md and AGENTS.override.md of CODEX_HOME into the prompt, and no configuration of 0.167.0 turns that
// off (B1 hostile-configuration probe). Then it records the CLI's effective MCP configuration: `codex mcp list
// --json` with the run's own settings, in the run's working directory and CODEX_HOME, on one stderr line; a
// listing that fails refuses the start. A name the person added gets the turn's catalog first, for the listing
// and the run read it. The listing also reads CODEX_HOME/config.toml, which the run ignores, so it shows at least
// every server the run has.
func codexSetup(vector []string) string {
	return `mkdir -p "$CODEX_HOME"
for f in "$CODEX_HOME/AGENTS.md" "$CODEX_HOME/AGENTS.override.md"; do
  if [ -e "$f" ]; then echo "uw: $f exists; the CLI would read it as instructions" >&2; exit 125; fi
done
` + codexrun.TurnCatalogScript(vector[slices.Index(vector, "-m")+1]) + shellJoin(codexrun.MCPListVector(vector)) + ` > /tmp/out/mcp.json || { echo "uw: codex mcp list failed" >&2; exit 125; }
printf '` + MCPConfigMarker + `%s\n' "$(tr -d '\n' < /tmp/out/mcp.json)" >&2
`
}

// vectorModel checks that the vector names exactly one model, with -m, and that it passes the
// product's Codex model guard.
func vectorModel(v []string) error {
	var found []string
	for i, w := range v {
		if strings.HasPrefix(w, "--model=") || (strings.HasPrefix(w, "-m") && w != "-m") {
			return fmt.Errorf("the vector sets a model with %q; use -m <model>", w)
		}
		if key, ok := configKey(v, i); ok && (key == "model" || strings.HasSuffix(key, "_model") || strings.HasSuffix(key, ".model")) {
			return fmt.Errorf("the vector sets the model key %q; use -m <model>", key)
		}
		if w == "-m" || w == "--model" {
			if i+1 >= len(v) {
				return errors.New("the vector ends with -m")
			}
			found = append(found, v[i+1])
		}
	}
	if len(found) != 1 {
		return fmt.Errorf("the vector must name exactly one model with -m, it names %d", len(found))
	}
	return models.ValidateName("codex", found[0])
}

// configKey returns the key of the -c or --config setting at v[i], in any spelling.
func configKey(v []string, i int) (string, bool) {
	var kv string
	switch w := v[i]; {
	case (w == "-c" || w == "--config") && i+1 < len(v):
		kv = v[i+1]
	case strings.HasPrefix(w, "--config="):
		kv = strings.TrimPrefix(w, "--config=")
	case strings.HasPrefix(w, "-c") && w != "-c":
		kv = strings.TrimPrefix(w, "-c")
	default:
		return "", false
	}
	key, _, _ := strings.Cut(kv, "=")
	return strings.TrimSpace(key), true
}
