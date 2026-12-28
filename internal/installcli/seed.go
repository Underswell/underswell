package installcli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// seed runs blocks 2 to 6 of the recipe for a new project volume. It refuses an existing
// volume, adopts nothing and removes nothing: after a stop the volume is left as it is.
func seed(ctx context.Context, r Runner, p recipe) error {
	_, err := seedSaying(ctx, r, p)
	return err
}

// seedSaying is seed, and returns what the person has to be told: that the history was cut.
func seedSaying(ctx context.Context, r Runner, p recipe) (string, error) {
	note, err := seedSteps(ctx, r, p)
	return note, seedRefused(err)
}

func seedSteps(ctx context.Context, r Runner, p recipe) (note string, err error) {
	volume := p.project.Volume()
	res, err := r.Run(ctx, p.inspect())
	if err != nil {
		return "", err
	}
	if res.Exit == 0 {
		return "", typedRefusal("volume_exists", fmt.Errorf("the volume %s already exists; it is not adopted and nothing was changed", volume))
	}
	if res.Exit != 1 || strings.TrimSpace(res.Stderr) != "Error response from daemon: get "+volume+": no such volume" {
		return "", fmt.Errorf("the inspect of %s did not answer exactly no such volume: %s", volume, lastLine(res.Stderr))
	}
	if _, err := must(ctx, r, "create the volume "+volume, p.create()); err != nil {
		return "", err
	}
	want, _ := json.Marshal(map[string]string{"uw.project": p.project.Name})
	if res, err = must(ctx, r, "read the labels of "+volume, p.labels()); err != nil {
		return "", err
	}
	if strings.TrimSpace(res.Stdout) != string(want) {
		return "", fmt.Errorf("the labels of %s are not exactly uw.project=%s; it is left as it is", volume, p.project.Name)
	}
	if _, err := must(ctx, r, "prepare the volume "+volume, p.prepare()); err != nil {
		return "", err
	}
	if err := initRepository(ctx, r, p); err != nil {
		return "", err
	}
	from, to, err := r.Pipe(ctx, p.pack(), p.indexPack())
	if err != nil {
		return "", err
	}
	if why := refusedHistory(from, to); why != "" {
		if note, err = seedCut(ctx, r, p, why); err != nil {
			return "", err
		}
	} else if from.Exit != 0 || to.Exit != 0 {
		return "", fmt.Errorf("the import failed (pack-objects %d, index-pack %d); the volume %s no longer validates and is left as it is", from.Exit, to.Exit, volume)
	}
	_, err = must(ctx, r, "create the branch "+p.project.Ref, p.updateRef())
	return note, err
}
