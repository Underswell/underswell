package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"underswell/internal/bridgetools"
	"underswell/internal/codexrun"
	"underswell/internal/copilotrun"
	"underswell/internal/models"
	"underswell/internal/opencoderun"
	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/streamwatch"
)

// runtime is the runtime of the attempt: an open product's is the chosen one with the open tool list.
func (a *attempt) runtime() Runtime {
	if a.prod.Open {
		return openRuntime{a.sel.rt.Runtime}
	}
	return a.sel.rt.Runtime
}

// openRuntime is a runtime whose CLI is given, and held to, the open list. The images, the session
// volume and the launch are the closed runtime's: the sign-in stays in the identity container.
type openRuntime struct{ Runtime }

func (r openRuntime) IdentityRunArgs(s IdentitySpec, check sandbox.MountChecker) ([]string, error) {
	args, err := r.Runtime.IdentityRunArgs(s, check)
	if err != nil {
		return nil, err
	}
	switch r.Name() {
	case "claude": // the CLI's MCP configuration tells the bridge which list to relay
		for i := range args {
			args[i] = strings.Replace(args[i], bridgeConfig, openBridgeConfig, 1)
		}
		return promptLater(args), nil
	case "codex":
		effort := s.Effort
		if effort == "" {
			effort = codexrun.DefaultEffort(s.Model)
		}
		vector, err := codexrun.OpenVectorAt(s.Model, effort)
		if err != nil {
			return nil, err
		}
		args, err = CodexIdentityRunArgs(CodexIdentitySpec{AttemptID: s.AttemptID, Image: s.Image, Network: s.Network,
			SockVolume: s.SockVolume, Vector: vector, Prompt: s.Prompt, Live: true, Slot: s.Slot}, check)
		if err != nil {
			return nil, err
		}
		return promptLater(args), nil
	case "opencode": // the same files, the configuration with the open list
		last := len(args) - 3 // the script, before "sh" and the prompt
		closed, err := ocScript(s.Model, false)
		if err != nil {
			return nil, err
		}
		open, err := ocScript(s.Model, true)
		if err != nil {
			return nil, err
		}
		args[last] = strings.Replace(args[last], closed, open, 1)
		return promptLater(args), nil
	case "copilot": // the same identity, the launcher's open launch
		args, err = copilotIdentityRunArgs("open", s, check)
		if err != nil {
			return nil, err
		}
		return promptLater(args), nil
	}
	return nil, errors.New("the " + r.Name() + " runtime has no open mode yet")
}

// The open turn's prompt holds the user's words, and every account of the host can read the arguments of a
// process: the script waits for the file, and givePrompt writes it from its stdin.
const (
	promptArg = `printf '%s' "$1" > /tmp/prompt.txt
`
	promptWait = `i=0
while [ ! -f /tmp/prompt.txt ]; do i=$((i+1)); [ "$i" -le 600 ] || { echo "uw: no prompt came" >&2; exit 125; }; sleep 0.1; done
`
	promptTake = `cat > /tmp/prompt.part && mv /tmp/prompt.part /tmp/prompt.txt`
)

// promptLater are identity arguments, which end in the script, "sh" and the prompt, without the prompt.
func promptLater(args []string) []string {
	args = slices.Clone(args[:len(args)-2])
	args[len(args)-1] = strings.Replace(args[len(args)-1], promptArg, promptWait, 1)
	return args
}

// handCut is a handing over of the prompt that did not end well: whether the CLI has it is not known.
type handCut struct{ error }

// givePrompt hands a started identity container the prompt that its script waits for.
func (e *Engine) givePrompt(ctx context.Context, a *attempt) error {
	res, err := e.cfg.Docker.Run(ctx, strings.NewReader(product.PromptOf(a.preamble, a.task.Instruction)),
		"exec", "--interactive", IdentityName(a.id), "sh", "-c", promptTake)
	if err != nil {
		said := res.Stderr + err.Error() // Docker's own answer, before any word of the provider's record
		why := ""
		if a.runtime().Name() == "opencode" { // an image without the open configuration has ended and said why
			why = e.stderrTail(ctx, a)
		}
		err = fmt.Errorf("give the prompt: %w: %s%s", err, strings.TrimSpace(res.Stderr), why)
		// Only an exec that the daemon never ran proves that the prompt was not delivered.
		if ctx.Err() == nil && (strings.Contains(said, "not running") || strings.Contains(said, "No such container")) {
			return err
		}
		return handCut{err}
	}
	return nil
}

var openBridgeConfig = strings.Replace(bridgeConfig, `"]}}}`, `","--open"]}}}`, 1)

func (r openRuntime) Watch(rd io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	switch r.Name() {
	case "codex":
		return codexrun.OpenWatch(rd, model, kill)
	case "opencode":
		return opencoderun.OpenWatch(rd, model, kill)
	case "copilot":
		return copilotrun.OpenWatch(rd, model, kill)
	}
	return streamwatch.WatchModel(rd, bridgetools.ExpectedInitToolsFor(true), model, kill)
}

// SetupOfTurn judges an OpenCode run for the model asked; the others as Setup.
func (r openRuntime) SetupOfTurn(model string, stderr func() string) *SetupRecord {
	if r.Name() == "opencode" {
		return ocJudge(model, true, stderr())
	}
	return r.Setup(stderr)
}

// Setup judges the recorded configuration of a Codex or OpenCode run against the open one.
func (r openRuntime) Setup(stderr func() string) *SetupRecord {
	if r.Name() == "opencode" {
		return ocJudge(models.OpenCodeLadder()[0], true, stderr())
	}
	rec := r.Runtime.Setup(stderr)
	if rec == nil || r.Name() != "codex" {
		return rec
	}
	if p, ok := rec.Payload.(map[string]any); ok {
		if list, ok := p["mcp_servers"].(json.RawMessage); ok {
			rec.Problem = ""
			if err := codexrun.CheckOpenMCPConfig(list); err != nil {
				rec.Problem = err.Error()
			}
		}
	}
	return rec
}
