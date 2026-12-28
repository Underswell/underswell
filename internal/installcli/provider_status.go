package installcli

import (
	"context"
	"fmt"
)

// providerStatus prints, per provider, whether its identity image and its session volume are
// on the daemon and what the last login's status check found, then the runtimes the
// application starts with. It reads the daemon's metadata and the login records: never a
// volume's content, and it asks the vendor nothing.
func providerStatus(ctx context.Context, std IO, env Env) error {
	for _, p := range providers {
		image, volume, last := "not built", "missing", "never"
		tag := identityTag(env.Images, p)
		res, err := env.Runner.Run(ctx, docker("image", "inspect", "--format", "{{.Id}}", tag))
		if err != nil {
			return err
		}
		built, err := inspectPresence("image", tag, res)
		if err != nil {
			return err
		}
		if built {
			image = "built"
		}
		if res, err = env.Runner.Run(ctx, docker("volume", "inspect", "--format", "{{.Name}}", p.Volume)); err != nil {
			return err
		}
		held, err := inspectPresence("volume", p.Volume, res)
		if err != nil {
			return err
		}
		if held {
			volume = "present"
		}
		s, found, err := LoadSession(env.StateDir, p.Name)
		if err != nil {
			return err
		}
		if found && s.Usable {
			last = "usable at " + s.Checked
		} else if found {
			last = "not usable at " + s.Checked
		}
		fmt.Fprintln(std.Stdout, "provider "+p.Name+": identity image "+image+", session volume "+volume+", last check "+last)
		if !found || !s.Usable || image != "built" {
			fmt.Fprintln(std.Stdout, "     next: underswell login "+p.Name)
		}
		if err := slotStatus(std, env, p); err != nil { // lanes B: a slot-2 login, when there was one
			return err
		}
	}
	rt := "none connected: no attempt can run until a login"
	if env.Images.Primary.Name != "" {
		rt = env.Images.Primary.Name
	}
	if env.Images.Extra.Name != "" {
		rt += ", and " + env.Images.Extra.Name
	}
	fmt.Fprintln(std.Stdout, "runtime:", rt)
	return nil
}
