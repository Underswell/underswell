// Package engine runs one attempt of a task on the step 1 topology: a per-attempt internal network,
// the egress proxy, the tool sandbox (internal/sandbox), and the identity container that runs the
// signed-in Claude Code CLI, joined by the MCP bridge on the unix socket. It watches every event
// the CLI emits (internal/streamwatch), destroys everything at the end, and stores the evidence and
// the settled record through internal/storage, which is the only writer of both.
package engine

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"underswell/internal/bridgetools"
	"underswell/internal/models"
	"underswell/internal/sandbox"
)

const (
	labelAttempt = "uw.attempt"

	identityUser = "10001:10100"
	proxyUser    = "10003:10003"

	// ProxyAlias is the name the identity container reaches the proxy by, on the
	// attempt's internal network.
	ProxyAlias = "proxy"
	ProxyPort  = "3128"
	proxyURL   = "http://" + ProxyAlias + ":" + ProxyPort

	sessionDir = "/session"
	maxPrompt  = 16 * 1024
	maxTurns   = 100
)

// IdentitySpec is what one identity container needs.
type IdentitySpec struct {
	AttemptID  string
	Image      string
	Network    string
	SockVolume string
	Model      string // an exact full ID of the approved catalog
	Effort     string // the entry's effort: Codex's reasoning effort, Claude's --effort; "" for none and the unit flag
	MaxTurns   int
	Prompt     string
	Slot       int // the execution slot: its own session volume (sandbox.SessionVolumeFor; lanes B), 0 is slot 1
}

// ProxySpec is what one proxy container needs.
type ProxySpec struct {
	AttemptID string
	Image     string
	Network   string
}

func NetworkName(attemptID string) string  { return "uw-" + attemptID + "-net" }
func ProxyName(attemptID string) string    { return "uw-" + attemptID + "-proxy" }
func IdentityName(attemptID string) string { return "uw-" + attemptID + "-identity" }
func attemptLabel(id string) string        { return "--label=" + ownerLabel(id) + "=" + id }
func roleLabel(role string) string         { return "--label=uw.role=" + role }

// NetworkCreateArgs creates the attempt's internal network: no route out, so the only way
// to the internet is the proxy's second leg.
func NetworkCreateArgs(attemptID string) []string {
	return []string{"network", "create", "--internal", attemptLabel(attemptID), roleLabel("network"), NetworkName(attemptID)}
}

// ProxyBridgeArgs gives the proxy its second leg, on Docker's default bridge: the proxy
// is the only container of the attempt that can reach the outside.
func ProxyBridgeArgs(attemptID string) []string {
	return []string{"network", "connect", "bridge", ProxyName(attemptID)}
}

// ProxyProbeArgs runs the proxy's probe mode inside the running proxy: can it reach any allowlisted host.
func ProxyProbeArgs(attemptID string) []string {
	return []string{"exec", ProxyName(attemptID), "/uw-proxy", "--allowlist", "/allowlist", "--probe"}
}

// agentFlags are the flags every agent container gets ("Flags for every agent container"):
// read-only root, capabilities dropped, no-new-privileges, the default seccomp profile (no flag),
// limits, an init process and the attempt label. The network, the user, mounts and tmpfs are added
// per container.
func agentFlags(attemptID, role, cpus, memory, pids string) []string {
	return []string{
		"--read-only",
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges",
		"--pids-limit=" + pids,
		"--memory=" + memory,
		"--memory-swap=" + memory,
		"--cpus=" + cpus,
		"--init",
		attemptLabel(attemptID),
		roleLabel(role),
	}
}

func join(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var networkPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

func checkCommon(attemptID, image, network string) error {
	switch {
	case !sandbox.ValidAttemptID(attemptID):
		return fmt.Errorf("attempt id %q is not a plain lower-case name of 4 to 40 characters", attemptID)
	case image == "":
		return errors.New("image is empty")
	case !networkPattern.MatchString(network):
		return fmt.Errorf("network name %q is not a plain name", network)
	}
	return nil
}

// ProxyRunArgs starts the attempt's egress proxy on the internal network under the alias
// the identity container uses. It has no volume and no environment: its allowlist is part
// of its image.
func ProxyRunArgs(s ProxySpec) ([]string, error) {
	if err := checkCommon(s.AttemptID, s.Image, s.Network); err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--detach", "--name=" + ProxyName(s.AttemptID)},
		agentFlags(s.AttemptID, "proxy", "0.5", "128m", "64"),
		[]string{
			"--tmpfs=/tmp:rw,nosuid,nodev,size=16m,uid=10003,mode=0700",
			"--user=" + proxyUser,
			"--network=" + s.Network, "--network-alias=" + ProxyAlias,
			s.Image, "--allowlist", "/allowlist", "--listen", ":" + ProxyPort,
		},
	), nil
}

// identityEnv is the whole environment of the identity container (the 4a vector's, and the
// ENABLE_CLAUDEAI_MCP_SERVERS=false). It holds no secret: the CLI's session is a volume, not a
// variable.
func identityEnv() []string {
	return []string{
		"--env=HOME=/home/agent",
		"--env=CLAUDE_CONFIG_DIR=" + sessionDir,
		"--env=DISABLE_TELEMETRY=1",
		"--env=DISABLE_AUTOUPDATER=1",
		"--env=CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		// The CLI may not switch the model itself, after a refusal or a model it cannot use.
		"--env=CLAUDE_CODE_DISABLE_REFUSAL_FALLBACK=1",
		"--env=CLAUDE_CODE_DISABLE_MODEL_ACCESS_FALLBACK=1",
		"--env=ENABLE_CLAUDEAI_MCP_SERVERS=false", "--env=HTTPS_PROXY=" + proxyURL,
		"--env=HTTP_PROXY=" + proxyURL,
		"--env=TERM=xterm",
	}
}

// LaunchVector is the argument vector of the CLI, exactly the one measured in spike 4a
// (native tools off, only the bridge as MCP server, settings and slash commands off, no
// session persistence) plus an explicit full model ID. There is no backup-model flag and
// no alias: the model is the one the engine chose, from the approved catalog.
func LaunchVector(model string, turns int) []string {
	return LaunchVectorAt(model, turns, "")
}

// LaunchVectorAt is LaunchVector with the entry's effort as "--effort <effort>" right after the
// model; "" passes no --effort, so LaunchVector is byte-identical to the measured vector.
func LaunchVectorAt(model string, turns int, effort string) []string {
	v := []string{"claude", "-p", "--output-format", "stream-json", "--verbose", "--model", model}
	if effort != "" {
		v = append(v, "--effort", effort)
	}
	return append(v, "--max-turns", strconv.Itoa(turns),
		"--tools", "", "--mcp-config", "/tmp/mcp.json", "--strict-mcp-config",
		"--permission-mode", "dontAsk", "--allowedTools", bridgetools.ToolPrefix+"*",
		"--setting-sources", "", "--disable-slash-commands", "--no-session-persistence")
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shellJoin quotes each word for sh so the vector survives as written (an empty word and
// the "*" of the allowed-tools pattern included).
func shellJoin(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		if plainWord.MatchString(w) {
			quoted[i] = w
		} else {
			quoted[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
		}
	}
	return strings.Join(quoted, " ")
}

// bridgeConfig is the MCP configuration of the CLI: the bridge shim, nothing else.
const bridgeConfig = `{"mcpServers":{"bridge":{"command":"/usr/local/bin/uw-bridge","args":["` + sandbox.SockPath + `"]}}}`

// identityScript writes the CLI's configuration and prompt, runs the CLI in tmux with
// `-p`, relays its stream to the container's stdout (which the engine follows), waits for
// it to finish and exits with its exit code. The prompt is the script's first argument.
func identityScript(vector []string) string {
	return tmuxScript("/tmp/work", `cat > /tmp/mcp.json <<'UW_MCP_EOF'
`+bridgeConfig+`
UW_MCP_EOF
`, vector)
}

// tmuxScript is the body of identityScript for any CLI: make workDir and enter it, write
// the prompt, run setup, then run the vector in tmux with the prompt on stdin.
func tmuxScript(workDir, setup string, vector []string) string {
	return `set -eu
mkdir -p ` + workDir + ` /tmp/out
cd ` + workDir + `
printf '%s' "$1" > /tmp/prompt.txt
` + setup + `cat > /tmp/run.sh <<'UW_RUN_EOF'
` + shellJoin(vector) + ` < /tmp/prompt.txt > /tmp/out/stream.jsonl 2> /tmp/out/stderr.txt
echo $? > /tmp/out/exit
UW_RUN_EOF
: > /tmp/out/stream.jsonl
SHELL=/bin/sh tmux new-session -d -s uw 'sh /tmp/run.sh'
` + scriptEnd
}

// scriptEnd passes on the stream until the CLI has written its exit code.
const scriptEnd = `tail -n +1 -F /tmp/out/stream.jsonl &
while [ ! -s /tmp/out/exit ]; do
  if ! tmux has-session -t uw 2>/dev/null; then
    sleep 1
    [ -s /tmp/out/exit ] || { echo "uw: the tmux session ended without an exit code" >&2; exit 125; }
  fi
  sleep 0.2
done
sleep 1
cat /tmp/out/stderr.txt >&2
exit "$(cat /tmp/out/exit)"
`

// IdentityRunArgs starts the attempt's identity container: the signed-in CLI with its
// native tools off, on the internal network with only the proxy to talk to, the socket
// volume shared with the sandbox, and the session volume that only this container mounts.
func IdentityRunArgs(s IdentitySpec, check sandbox.MountChecker) ([]string, error) {
	if err := checkCommon(s.AttemptID, s.Image, s.Network); err != nil {
		return nil, err
	}
	if err := models.ValidateName("claude", s.Model); err != nil {
		return nil, err
	}
	if s.Effort != "" && !slices.Contains(models.ClaudeEfforts(), s.Effort) {
		return nil, fmt.Errorf("the effort %q is not one of the Claude runtime's measured efforts", s.Effort)
	}
	if s.MaxTurns < 1 || s.MaxTurns > maxTurns {
		return nil, fmt.Errorf("max turns %d is not between 1 and %d", s.MaxTurns, maxTurns)
	}
	if strings.TrimSpace(s.Prompt) == "" || strings.ContainsRune(s.Prompt, 0) || len(s.Prompt) > maxPrompt {
		return nil, fmt.Errorf("the prompt must be 1 to %d bytes of text", maxPrompt)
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
			"--volume=" + sandbox.SessionVolumeFor(sandbox.SessionVolume, s.Slot) + ":" + sessionDir,
		},
		identityEnv(),
		[]string{s.Image, "sh", "-c", identityScript(LaunchVectorAt(s.Model, s.MaxTurns, s.Effort)), "sh", s.Prompt},
	), nil
}
