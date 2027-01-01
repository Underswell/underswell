package installcli

import (
	"context"
	"strings"
)

// runningNow are this installation's containers that run.
func runningNow(ctx context.Context, env Env) (map[string]bool, error) {
	res, err := must(ctx, env.Runner, "see what runs", docker("ps", "--all",
		"--filter", "label=com.docker.compose.project=uwinstall", "--format", "{{.State}} {{.Names}}"))
	if err != nil {
		return nil, err
	}
	running := map[string]bool{}
	for _, line := range strings.Split(res.Stdout, newline) {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "running" {
			running[f[1]] = true
		}
	}
	return running, nil
}

// serves says whether what an installation of this form keeps running does run: the forwarder and the database, with a
// project also the application and the delivery watch, without one the console's page when there is a console.
func serves(ctx context.Context, env Env, registered bool) (bool, error) {
	running, err := runningNow(ctx, env)
	if err != nil {
		return false, err
	}
	need := []string{netContainer, dbContainer}
	if registered {
		need = append(need, appContainer, deliverContainer)
	} else if env.Images.Console != "" {
		need = append(need, appContainer)
	}
	for _, name := range need {
		if !running[name] {
			return false, nil
		}
	}
	return true, nil
}
