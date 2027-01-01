package installcli

import (
	"context"
	"fmt"

	"underswell/internal/copilotrun"
)

// copilotQuestionCmd is the launcher in this release's identity image, behind the login's proxy, with the
// volume read-only and exactly the candidate's token file. The question is on stdin.
func copilotQuestionCmd(volume, image, candidate string) (Cmd, error) {
	vector, err := copilotrun.Vector("login", copilotModel)
	if err != nil {
		return Cmd{}, err
	}
	owner := ",uid=10001,gid=10100,mode=0700"
	a := append([]string{"run", "--rm", "-i"}, loginHarden...)
	a = append(a, "--network="+loginNet, "--user=10001:10100", "--volume="+volume+":/session:ro",
		"--tmpfs=/tmp:rw,size=192m"+owner, "--tmpfs=/home/agent:rw,size=64m"+owner, "--env=HOME=/home/agent",
		"--env=HTTPS_PROXY=http://proxy:3128", "--env=HTTP_PROXY=http://proxy:3128")
	for _, e := range proxyEnv {
		a = append(a, "--env="+e)
	}
	a = append(a, "--entrypoint=sh", image, "-c", `mkdir -p /tmp/out /home/agent/work && cd /home/agent/work && exec "$@"`, "uw-copilot")
	c := docker(append(append(a, vector...), candidate)...)
	c.Stdin = copilotWord
	return c, nil
}

// copilotQuestion asks the short question of a sign-in; s names this release's images.
func copilotQuestion(std IO, env Env, slot int, s Session) copilotAsk {
	return func(ctx context.Context, candidate string) (string, *copilotrun.Why, error) {
		c, err := copilotQuestionCmd(copilotVendor.inSlot(slot).Volume, s.Image, candidate)
		if err != nil {
			return "", nil, err
		}
		done, err := openProxy(ctx, std, env, s.Proxy)
		defer done()
		if err != nil {
			return "", nil, err
		}
		res, err := env.Runner.Run(ctx, c)
		if err != nil {
			return "", nil, fmt.Errorf("docker could not be run: %w", err)
		}
		return copilotJudge(res)
	}
}
