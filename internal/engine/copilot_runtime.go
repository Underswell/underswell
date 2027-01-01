package engine

import (
	"io"

	"underswell/internal/copilotrun"
	"underswell/internal/sandbox"
	"underswell/internal/streamwatch"
)

// SubjectCopilotSetup is the subject of the Copilot identity's setup record.
const SubjectCopilotSetup = "copilot/setup"

// Copilot is the GitHub Copilot CLI, started through uw-bridge's launcher.
type Copilot struct{}

func (Copilot) Name() string          { return "copilot" }
func (Copilot) IdentityImage() string { return "uw-identity:copilot" }
func (Copilot) ProxyImage() string    { return "uw-proxy:copilot" }
func (Copilot) SessionVolume() string { return sandbox.CopilotSessionVolume }
func (Copilot) Models() []string      { return []string{"copilot/auto"} }

func (Copilot) ValidateModel(id string) error {
	_, err := copilotrun.Argv("task", id)
	return err
}

func (Copilot) IdentityRunArgs(s IdentitySpec, check sandbox.MountChecker) ([]string, error) {
	return copilotIdentityRunArgs("task", s, check)
}

func (Copilot) Watch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return copilotrun.Watch(r, model, kill)
}

func (Copilot) Setup(stderr func() string) *SetupRecord {
	payload, problem := copilotrun.CheckSetup(stderr())
	return &SetupRecord{Kind: KindMCPConfig, Subject: SubjectCopilotSetup, Payload: payload, Problem: problem}
}
