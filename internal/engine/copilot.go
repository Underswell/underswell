package engine

import (
	"errors"
	"fmt"
	"strings"

	"underswell/internal/copilotrun"
	"underswell/internal/sandbox"
)

// errEffortCopilot refuses an entry effort: the program is given none.
var errEffortCopilot = errors.New("the Copilot runtime takes no effort")

// copilotIdentityRunArgs is OpenCode's identity with uw-copilot-session read-only at /session and
// the launcher in tmux: it alone reads the token and sets the program's environment.
func copilotIdentityRunArgs(launch string, s IdentitySpec, check sandbox.MountChecker) ([]string, error) {
	if err := checkCommon(s.AttemptID, s.Image, s.Network); err != nil {
		return nil, err
	}
	vector, err := copilotrun.Vector(launch, s.Model)
	if err != nil {
		return nil, err
	}
	if s.Effort != "" {
		return nil, errEffortCopilot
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
			"--volume=" + sandbox.SessionVolumeFor(sandbox.CopilotSessionVolume, s.Slot) + ":" + sessionDir + ":ro",
			"--env=HOME=/home/agent",
			"--env=HTTPS_PROXY=" + proxyURL,
			"--env=HTTP_PROXY=" + proxyURL,
			"--env=TERM=xterm",
		},
		[]string{s.Image, "sh", "-c", tmuxScript(copilotrun.WorkDir, copilotrun.SetupScript(), vector), "sh", s.Prompt},
	), nil
}
