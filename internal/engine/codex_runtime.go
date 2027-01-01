package engine

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"underswell/internal/codexrun"
	"underswell/internal/models"
	"underswell/internal/sandbox"
	"underswell/internal/streamwatch"
)

// Codex is the product's signed-in Codex CLI, with exactly the launch that was proved live:
// CodexIdentityRunArgs with Live and codexrun.Vector, the proxy uw-proxy:codex (chatgpt.com:443 and
// auth.openai.com:443 only) and the owner's session uw-codex-session at /session as CODEX_HOME (55-12b).
// Its ordered defaults are gpt-6-luna, then gpt-5.6-luna (56c); every model of the approved catalog is
// selectable.
type Codex struct{}

func (Codex) Name() string                  { return "codex" }
func (Codex) IdentityImage() string         { return "uw-identity:codex" }
func (Codex) ProxyImage() string            { return "uw-proxy:codex" }
func (Codex) SessionVolume() string         { return sandbox.CodexSessionVolume }
func (Codex) Models() []string              { return models.CodexLadder() }
func (Codex) ValidateModel(id string) error { return models.ValidateName("codex", id) }

// IdentityRunArgs is the live launch of C9 B2. codex exec has no turn cap: MaxTurns is Claude's,
// and the engine's run timeout bounds a Codex run.
func (Codex) IdentityRunArgs(s IdentitySpec, check sandbox.MountChecker) ([]string, error) {
	if err := models.ValidateName("codex", s.Model); err != nil {
		return nil, err
	}
	effort := s.Effort
	if effort == "" {
		effort = codexrun.DefaultEffort(s.Model) // an attempt opened with no selection (the unit flag)
	}
	vector, err := codexrun.VectorAt(s.Model, effort)
	if err != nil {
		return nil, err
	}
	return CodexIdentityRunArgs(CodexIdentitySpec{AttemptID: s.AttemptID, Image: s.Image, Network: s.Network,
		SockVolume: s.SockVolume, Vector: vector, Prompt: s.Prompt, Live: true, Slot: s.Slot}, check)
}

func (Codex) Watch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return codexrun.Watch(r, model, kill)
}

// Setup is the effective MCP configuration that the identity recorded on its stderr before the CLI
// started: evidence of every attempt, and a problem unless it is exactly the bridge.
func (Codex) Setup(stderr func() string) *SetupRecord {
	rec := &SetupRecord{Kind: KindMCPConfig, Subject: SubjectMCPConfig}
	var found []string
	for _, line := range strings.Split(stderr(), "\n") {
		if v, ok := strings.CutPrefix(line, MCPConfigMarker); ok {
			found = append(found, v)
		}
	}
	if len(found) != 1 {
		rec.Payload = map[string]any{"recorded": len(found)}
		rec.Problem = fmt.Sprintf("the identity recorded %d effective MCP configurations, want 1", len(found))
		return rec
	}
	list := []byte(found[0])
	if json.Valid(list) {
		rec.Payload = map[string]any{"mcp_servers": json.RawMessage(list)}
	} else {
		rec.Payload = map[string]any{"mcp_servers_unparsed": found[0]}
	}
	if err := codexrun.CheckMCPConfig(list); err != nil {
		rec.Problem = err.Error()
	}
	return rec
}
