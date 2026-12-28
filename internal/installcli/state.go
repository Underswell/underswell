package installcli

import (
	"context"
	"fmt"
)

// installed reports whether an earlier up finished: the secrets volume exists and holds the
// marker. A missing volume is a new installation; any other answer is an error, never a guess.
func installed(ctx context.Context, env Env) (bool, error) {
	res, err := env.Runner.Run(ctx, docker("volume", "inspect", volumes[0]))
	if err != nil {
		return false, err
	}
	present, err := inspectPresence("volume", volumes[0], res)
	if err != nil || !present {
		return false, err
	}
	res, err = env.Runner.Run(ctx, markerCmd(env.Images))
	if err != nil {
		return false, err
	}
	switch res.Exit {
	case 0:
		return true, nil
	case 1:
		return false, nil
	}
	return false, fmt.Errorf("the marker check exited %d: %s", res.Exit, lastLine(res.Stderr))
}
