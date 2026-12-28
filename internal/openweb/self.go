package openweb

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"underswell/internal/openimage"
)

// Self completes a job's template with what only the daemon knows: the application's container names the image,
// the network, the daemon's socket on the host and the volume of the passwords.
func Self(d openimage.Docker, template openimage.Job) func(context.Context) (openimage.Job, error) {
	return func(ctx context.Context) (openimage.Job, error) {
		j := template
		out, err := d.Output(ctx, "ps", "--quiet", "--no-trunc", "--filter", "label=com.docker.compose.project=uwinstall",
			"--filter", "label=com.docker.compose.service=app")
		if err != nil {
			return j, err
		}
		ids := strings.Fields(out)
		if len(ids) != 1 {
			return j, errors.New("the application's own container was not found")
		}
		if out, err = d.Output(ctx, "inspect", "--type=container", "--format", "{{json .}}", ids[0]); err != nil {
			return j, err
		}
		var in struct {
			Config     struct{ Image string }
			HostConfig struct{ NetworkMode string }
			Mounts     []struct{ Name, Source, Destination string }
		}
		if err := json.Unmarshal([]byte(out), &in); err != nil {
			return j, err
		}
		j.App, j.Network = in.Config.Image, in.HostConfig.NetworkMode
		for _, m := range in.Mounts {
			switch m.Destination {
			case "/run/docker.sock":
				j.Socket = m.Source
			case j.SecretsDir:
				j.Secrets = m.Name
			}
		}
		if j.Socket == "" || j.Secrets == "" {
			return j, errors.New("the application's container lacks the mounts that a job needs")
		}
		return j, nil
	}
}
