package installcli

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// providerStatus prints, per provider, whether its identity image and its session volume are
// on the daemon and what the last login's status check found (for Copilot also whether its volume holds the token it marked), then the runtimes the
// application starts with. It reads the daemon's metadata and the login records, and looks into a
// signed-in volume read-only (names and Copilot's mark); it asks the vendor nothing. What serves is read from the application's
// container; a record that does not read is said for its own provider only.
func providerStatus(ctx context.Context, std IO, env Env) error {
	var serving []string
	lost := map[string]bool{} // needs a sign-in: it can serve nobody now
	args, err := runningArgs(ctx, env)
	var now []Connected
	if err == nil {
		now, err = servingRuntimes(args, env.Images)
	}
	if err != nil {
		fmt.Fprintln(std.Stdout, "what serves now is not known:", err)
	}
	if len(now) > 0 { // the arguments of a stopped application serve nobody
		running, err := runningNow(ctx, env)
		if err != nil {
			return err
		}
		if !running[appContainer] {
			now = nil
		}
	}
	for _, c := range now {
		serving = append(serving, c.Name)
	}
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
			last = "unreadable: " + err.Error()
		} else if found && s.Usable {
			last = "usable at " + s.Checked
		} else if found {
			last = "not usable at " + s.Checked
		}
		fmt.Fprintln(std.Stdout, "provider "+p.Name+": identity image "+image+", session volume "+volume+", last check "+last)
		needs, unread := !found || !s.Usable || image != "built", false
		gone := !held // seen to be without a sign-in
		if !needs {
			take, _, err := slotAnswer(ctx, env, p, 1, false)
			if err != nil { // not seen to be lost
				fmt.Fprintln(std.Stdout, "     the sign-in could not be read:", err)
				unread = true
			}
			needs = err == nil && !take
			gone = gone || needs
		} else if held && slices.Contains(serving, p.Name) {
			why, err := needsSignIn(ctx, env, p, 1)
			gone = err == nil && why != ""
		}
		lost[p.Name] = gone
		switch {
		case slices.Contains(serving, p.Name) && needs:
			fmt.Fprintln(std.Stdout, "     serving, needs sign-in")
		case slices.Contains(serving, p.Name):
			fmt.Fprintln(std.Stdout, "     serving")
		case needs:
			fmt.Fprintln(std.Stdout, "     needs sign-in")
		case unread:
		default:
			fmt.Fprintln(std.Stdout, "     signed in, not used yet: underswell up")
		}
		if needs {
			fmt.Fprintln(std.Stdout, "     next: underswell login "+p.Name)
		}
		if err := slotStatus(std, env, p); err != nil { // lanes B: a slot-2 login, when there was one
			fmt.Fprintln(std.Stdout, "provider "+p.Name+" slot 2: unreadable:", err)
		}
	}
	names := []string{env.Images.Primary.Name}
	for _, x := range env.Images.extras() {
		names = append(names, x.Name)
	}
	if len(serving) > 0 { // what the container runs, whatever the records say
		names = serving
	}
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == "" || lost[n] })
	rt := "none connected: no attempt can run until a login"
	if len(names) > 0 {
		rt = strings.Join(names, ", and ")
	}
	fmt.Fprintln(std.Stdout, "runtime:", rt)
	return nil
}
