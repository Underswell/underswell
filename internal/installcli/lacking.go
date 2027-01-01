package installcli

import (
	"context"

	"underswell/internal/hostarch"
)

// lacking names what c needs to start and this machine does not hold: its identity image, the proxy
// image built here, or its session volume; empty is nothing. A proxy of the release table is pulled.
func lacking(ctx context.Context, env Env, c Connected) (string, error) {
	p := providerNamed(c.Name)
	wanted := []struct{ kind, name, is string }{{"image", c.Identity, "identity image"}}
	if len(p.Allowlist) > 0 {
		wanted = append(wanted, struct{ kind, name, is string }{"image", c.Proxy, "proxy image"})
	}
	wanted = append(wanted, struct{ kind, name, is string }{"volume", p.Volume, "session volume"})
	for _, w := range wanted {
		format := "{{.Id}}"
		if w.kind == "volume" {
			format = "{{.Name}}"
		}
		res, err := env.Runner.Run(ctx, docker(w.kind, "inspect", "--format", format, w.name))
		if err != nil {
			return "", err
		}
		if present, err := inspectPresence(w.kind, w.name, res); err != nil || !present {
			return w.is, err
		}
	}
	return "", nil
}

// unready is what keeps c from being let in as new: what lacking names, or an image built here that
// is not the one of this release's build key. An image of the release table is pinned by the table.
func unready(ctx context.Context, env Env, c Connected) (string, error) {
	if lack, err := lacking(ctx, env, c); err != nil || lack != "" {
		return lack, err
	}
	p := providerNamed(c.Name)
	key, err := identityKey(hostarch.Here, env.Images, p)
	if err != nil {
		return "", err
	}
	if made, err := builtFor(ctx, env, "uw-identity-"+p.Name, key, c.Identity); err != nil || !made {
		return "identity image of this release", err
	}
	if len(p.Allowlist) == 0 {
		return "", nil
	}
	if key, err = proxyKey(hostarch.Here, env.Images, p); err != nil {
		return "", err
	}
	if made, err := builtFor(ctx, env, "uw-proxy-"+p.Name, key, c.Proxy); err != nil || !made {
		return "proxy image of this release", err
	}
	return "", nil
}
