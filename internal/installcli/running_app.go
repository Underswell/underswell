package installcli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// runningArgs is the command of the application's container, running or stopped, once it is seen to be
// this installation's; none when there is no such container.
func runningArgs(ctx context.Context, env Env) ([]string, error) {
	res, err := must(ctx, env.Runner, "look for the application",
		docker("ps", "--all", "--filter", "name=^"+appContainer+"$", "--format", "{{.Names}}"))
	if err != nil || strings.TrimSpace(res.Stdout) == "" {
		return nil, err
	}
	res, err = must(ctx, env.Runner, "read the application's arguments", docker("inspect", "--format", appArgsFormat, appContainer))
	if err != nil {
		return nil, err
	}
	command, ours := strings.CutPrefix(strings.TrimSpace(res.Stdout), "uwinstall app ")
	var args []string
	if !ours || json.Unmarshal([]byte(command), &args) != nil {
		return nil, errors.New("the container " + appContainer + " is not one this installation made: it is left as it is")
	}
	return args, nil
}

// appArgsFormat reads the composition's own labels and then the command.
const appArgsFormat = `{{index .Config.Labels "com.docker.compose.project"}} {{index .Config.Labels "com.docker.compose.service"}} {{json .Config.Cmd}}`
