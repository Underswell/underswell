package engine

import (
	"fmt"
	"strings"

	"underswell/internal/opencoderun"
	"underswell/internal/sandbox"
)

// OpenCodeIdentitySpec is what one OpenCode identity container needs. Vector and Env are
// opencoderun's: exactly opencoderun.Vector and opencoderun.Env, refused otherwise.
type OpenCodeIdentitySpec struct {
	AttemptID  string
	Image      string
	Network    string
	SockVolume string
	Vector     []string
	Env        []string
	Prompt     string
	Slot       int // the execution slot: its own session volume (lanes B), 0 is slot 1
}

// OpenCodeIdentityRunArgs starts the attempt's OpenCode identity container: the isolation flags and
// topology of the Codex one, the owner's uw-opencode-session read-only at /session (the setup links its
// key file into the CLI's data path), the fixed environment, and the vector run in tmux with the
// prompt on stdin.
func OpenCodeIdentityRunArgs(s OpenCodeIdentitySpec, check sandbox.MountChecker) ([]string, error) {
	if err := checkCommon(s.AttemptID, s.Image, s.Network); err != nil {
		return nil, err
	}
	if err := opencoderun.CheckVector(s.Vector); err != nil {
		return nil, err
	}
	if err := ocCheckEnv(s.Env); err != nil {
		return nil, err
	}
	if strings.TrimSpace(s.Prompt) == "" || strings.ContainsRune(s.Prompt, 0) || len(s.Prompt) > maxPrompt {
		return nil, fmt.Errorf("the prompt must be 1 to %d bytes of text", maxPrompt)
	}
	if err := check.Check(sandbox.Mount{Source: s.SockVolume, Target: sandbox.SockDir, Volume: true}); err != nil {
		return nil, err
	}
	script, err := ocScript(s.Vector[5], false) // the checked vector's model
	if err != nil {
		return nil, err
	}
	env := []string{
		"--env=HOME=/home/agent",
		"--env=HTTPS_PROXY=" + proxyURL,
		"--env=HTTP_PROXY=" + proxyURL,
		"--env=TERM=xterm",
	}
	for _, kv := range s.Env {
		env = append(env, "--env="+kv)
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
			"--volume=" + sandbox.SessionVolumeFor(sandbox.OpenCodeSessionVolume, s.Slot) + ":" + sessionDir + ":ro",
		},
		env,
		[]string{s.Image, "sh", "-c", tmuxScript(opencoderun.WorkDir, script, s.Vector), "sh", s.Prompt},
	), nil
}
