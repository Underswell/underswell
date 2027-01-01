package installcli

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// chooseRuntimes is the table with the runtimes of an ordinary start: what serves stays, in its order,
// and every signed-in provider that is ready is added at the end. With nobody serving it is the
// records' own table.
func chooseRuntimes(ctx context.Context, std IO, env Env) (Images, error) {
	m := env.Images
	args, err := runningArgs(ctx, env)
	if err != nil {
		return m, err
	}
	serving, err := servingRuntimes(args, m)
	if err != nil || len(serving) == 0 {
		if err != nil {
			return m, err
		}
		return startTable(ctx, std, env)
	}
	out, err := leftOut(ctx, std, env, serving...)
	if err != nil {
		return m, err
	}
	var chosen []Connected
	for _, now := range serving {
		if slices.Contains(out, now.Name) {
			continue
		}
		c, err := staying(ctx, std, env, now)
		if err != nil {
			return m, err
		}
		chosen = append(chosen, c)
	}
	var signed []string
	for _, name := range startOrder() {
		s, found, err := LoadSession(env.StateDir, name)
		if err != nil {
			fmt.Fprintln(std.Stdout, name+": left as it is:", err)
		}
		if err != nil || !found || !s.Usable || slices.Contains(out, name) {
			continue
		}
		if slices.ContainsFunc(chosen, func(c Connected) bool { return c.Name == name }) {
			signed = append(signed, name)
			continue
		}
		c := recorded(m, s)
		lack, err := unready(ctx, env, c)
		if err != nil {
			return m, err
		}
		if lack != "" {
			fmt.Fprintln(std.Stdout, name+": signed in, not used: its "+lack+" is not on this machine; next: underswell login "+name)
			continue
		}
		chosen, signed = append(chosen, c), append(signed, name)
	}
	if len(chosen) == 0 { // every one that serves is left out: the application stays as it is
		return m, fmt.Errorf("%s: no sign-in holds and no other provider can start: nothing was replaced; next: underswell login %s",
			strings.Join(out, ", "), out[0])
	}
	m.Primary, m.Extras, m.Providers = chosen[0], chosen[1:], strings.Join(signed, ",")
	return m, nil
}

// noImage is an image of c that is not here, or empty.
func noImage(ctx context.Context, env Env, c Connected) (string, error) {
	images := []string{c.Identity}
	if len(providerNamed(c.Name).Allowlist) > 0 {
		images = append(images, c.Proxy)
	}
	for _, image := range images {
		res, err := env.Runner.Run(ctx, docker("image", "inspect", "--format", "{{.Id}}", image))
		if err != nil {
			return "", err
		}
		if held, err := inspectPresence("image", image, res); err != nil || !held {
			return "image " + image, err
		}
	}
	return "", nil
}

// startTable is the table when nobody serves: the lost and the not ready stop no other.
func startTable(ctx context.Context, std IO, env Env) (Images, error) {
	out, err := leftOut(ctx, std, env)
	if err != nil {
		return env.Images, err
	}
	m, err := withSessions(env.Images, env.StateDir, out...)
	if err != nil || len(m.extras()) == 0 {
		return m, err
	}
	ready := 0
	var said, lacked []string
	for _, c := range append([]Connected{m.Primary}, m.extras()...) {
		lack, err := noImage(ctx, env, c)
		if err != nil {
			return m, err
		}
		if lack == "" {
			ready++
		} else {
			lacked = append(lacked, c.Name)
			said = append(said, c.Name+": signed in, not used: its "+lack+" is not on this machine; next: underswell login "+c.Name)
		}
	}
	if ready > 0 { // left out of the runtimes and of the names alike
		for _, line := range said {
			fmt.Fprintln(std.Stdout, line)
		}
		return withSessions(env.Images, env.StateDir, append(out, lacked...)...)
	}
	return m, nil
}
