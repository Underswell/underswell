package installcli

import (
	"context"
	"fmt"
)

// recorded is the runtime that a login record names, with this release's proxy where it records none.
func recorded(m Images, s Session) Connected {
	proxy := s.Proxy
	if proxy == "" {
		proxy = providerNamed(s.Provider).proxy(m)
	}
	return Connected{s.Provider, s.Image, proxy}
}

// staying is what a runtime that serves now starts with: its record's images when they are here, else
// those it serves with. None of the two here is refused, before anything is replaced.
func staying(ctx context.Context, std IO, env Env, now Connected) (Connected, error) {
	p := providerNamed(now.Name)
	if len(p.Allowlist) == 0 {
		now.Proxy = p.proxy(env.Images)
	}
	s, found, err := LoadSession(env.StateDir, now.Name)
	if err == nil && found {
		if lack, err := unready(ctx, env, recorded(env.Images, s)); err != nil || lack == "" {
			return recorded(env.Images, s), err
		}
	}
	lack, lerr := lacking(ctx, env, now)
	if lerr != nil {
		return now, lerr
	}
	if lack != "" {
		return now, fmt.Errorf("the %s of %s, which serves now, is not on this machine: nothing was replaced; next: underswell login %s",
			lack, now.Name, now.Name)
	}
	if err != nil || !found || !s.Usable {
		fmt.Fprintln(std.Stdout, now.Name+": stays and needs a sign-in: underswell login "+now.Name)
	}
	return now, nil
}
