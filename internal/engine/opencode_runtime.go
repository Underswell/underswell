package engine

import (
	"errors"
	"io"

	"underswell/internal/models"
	"underswell/internal/opencoderun"
	"underswell/internal/sandbox"
	"underswell/internal/streamwatch"
)

// SubjectOpenCodeSetup is the subject of the OpenCode identity's setup record (kind mcp-config): the
// version, the effective configuration, the models the CLI can resolve and the key file's presence.
const SubjectOpenCodeSetup = "opencode/setup"

// OpenCode is the OpenCode CLI on route R-D: OpenCode's own provider with the owner's key in
// uw-opencode-session, the one-model ladder opencode/claude-sonnet-5-5 with no variant, the proxy
// uw-proxy:opencode (opencode.ai:443 only) and the fixed launch of opencoderun. It runs only where the
// flags name it: the throwaway install of the qualification.
type OpenCode struct{}

func (OpenCode) Name() string                  { return "opencode" }
func (OpenCode) IdentityImage() string         { return "uw-identity:opencode" }
func (OpenCode) ProxyImage() string            { return "uw-proxy:opencode" }
func (OpenCode) SessionVolume() string         { return sandbox.OpenCodeSessionVolume }
func (OpenCode) Models() []string              { return models.OpenCodeLadder() }
func (OpenCode) ValidateModel(id string) error { return models.ValidateName("opencode", id) }

// errEffortOpenCode refuses an entry effort: the CLI is run with no --variant.
var errEffortOpenCode = errors.New("the OpenCode runtime takes no effort: it passes no --variant")

// IdentityRunArgs is the fixed launch. The CLI has no turn cap and no variant here: MaxTurns is
// Claude's, the engine's run timeout bounds an OpenCode run, and the entry's effort is empty.
func (OpenCode) IdentityRunArgs(s IdentitySpec, check sandbox.MountChecker) ([]string, error) {
	if err := models.ValidateName("opencode", s.Model); err != nil {
		return nil, err
	}
	if s.Effort != "" {
		return nil, errEffortOpenCode
	}
	vector, err := opencoderun.Vector(s.Model)
	if err != nil {
		return nil, err
	}
	return OpenCodeIdentityRunArgs(OpenCodeIdentitySpec{AttemptID: s.AttemptID, Image: s.Image, Network: s.Network,
		SockVolume: s.SockVolume, Vector: vector, Env: ocEnv(), Prompt: s.Prompt, Slot: s.Slot}, check)
}

func (OpenCode) Watch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return opencoderun.Watch(r, model, kill)
}

// Setup is what the identity recorded on its stderr before the CLI started: evidence of every
// attempt, and a problem unless it is exactly the fixed setup with the key file present.
func (o OpenCode) Setup(stderr func() string) *SetupRecord {
	return o.SetupOfTurn(models.OpenCodeLadder()[0], stderr)
}

// SetupOfTurn is Setup for the model that the turn asked for.
func (OpenCode) SetupOfTurn(model string, stderr func() string) *SetupRecord {
	return ocJudge(model, false, stderr())
}
