package installcli

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// slotAnswer is the one answer for a provider's slot, asked by every start, check, resume and status: taken, left out
// and told (why), or an error, which stops before anything is replaced. serving: the application runs it now. Only a
// sign-in that was seen to be lost is lost; Copilot also serves only with a record that is usable.
func slotAnswer(ctx context.Context, env Env, p provider, slot int, serving bool) (take bool, why string, err error) {
	s, found, rerr := loadSession(env.StateDir, p.Name, slot)
	usable := rerr == nil && found && s.Usable // one that does not read is told where it is read
	if !usable && !serving {
		return false, "", nil
	}
	if !usable && p.Name == copilotVendor.Name {
		return false, "needs sign-in; next: " + loginLine(p.Name, slot), nil
	}
	why, err = needsSignIn(ctx, env, p, slot)
	return err == nil && why == "", why, err
}

// needsSignIn looks at the slot's volume: "" when it holds a sign-in, else what is said of it. A volume that is gone is
// not made by asking; Copilot's must also hold the token that its record marked.
func needsSignIn(ctx context.Context, env Env, p provider, slot int) (string, error) {
	volume := p.inSlot(slot).Volume
	res, err := env.Runner.Run(ctx, docker("volume", "inspect", volume))
	if err != nil {
		return "", err
	}
	held, err := inspectPresence("volume", volume, res)
	if err != nil {
		return "", err
	}
	not := !held
	switch {
	case held && p.Name == copilotVendor.Name:
		not, err = copilotNotOurs(ctx, env, slot)
	case held:
		not, err = noSession(ctx, env, volume)
	}
	if err != nil {
		return "", err
	}
	if not {
		return "needs sign-in; next: " + loginLine(p.Name, slot), nil
	}
	return "", nil
}

// noSession looks into a volume, read-only: whether it holds no more than what a sign-in that was broken off leaves
// (locks, logs, temporary files). No answer is an error.
func noSession(ctx context.Context, env Env, volume string) (bool, error) {
	held, err := must(ctx, env.Runner, "look into the volume "+volume, docker("run", "--rm", "--network=none", "--entrypoint=sh",
		"--volume="+volume+":/session:ro", env.Images.App, "-c", "ls -A /session"))
	if err != nil {
		return false, err
	}
	for _, n := range strings.Fields(held.Stdout) {
		if n != "log" && n != "tmp" && !strings.HasSuffix(n, ".lock") {
			return false, nil
		}
	}
	return true, nil
}

// leftOut are the providers that a start does not take: its record says usable, or it serves now, and it needs a
// sign-in. Each is said.
func leftOut(ctx context.Context, std IO, env Env, serving ...Connected) ([]string, error) {
	var out []string
	for _, name := range startOrder() {
		serves := slices.ContainsFunc(serving, func(c Connected) bool { return c.Name == name })
		_, why, err := slotAnswer(ctx, env, providerNamed(name), 1, serves)
		if err != nil {
			return nil, err
		}
		if why != "" {
			fmt.Fprintln(std.Stdout, name+": "+why)
			out = append(out, name)
		}
	}
	return out, nil
}
