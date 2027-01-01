package installcli

import (
	"context"
	"fmt"
	"strings"

	"underswell/internal/openimage"
)

// gcName is an object as the lines show it: an image id without its algorithm, cut to twelve digits.
func gcName(kind, name string) string {
	if kind == "image" {
		name = strings.TrimPrefix(name, "sha256:")
		if len(name) > 12 {
			name = name[:12]
		}
	}
	return name
}

// gcRun selects what goes and says it, one line per object. Without Apply it removes nothing. With it, each
// object goes by one docker image rm or docker volume rm, and one that fails is said and does not stop the
// others; the run then ends with an error. It runs under the installation's lock and never while an upgrade
// or a rollback is open.
func gcRun(ctx context.Context, std IO, env Env, opt GCOptions) error {
	if err := refuseOpen(env.StateDir); err != nil {
		return err
	}
	release, err := holdLock(env.StateDir)
	if err != nil {
		return err
	}
	defer release()
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	in, err := gcRead(ctx, env, opt)
	if err != nil {
		return err
	}
	plan := selectGC(in)
	for _, k := range plan.Kept {
		fmt.Fprintf(std.Stdout, "kept %s %s: %s%s", k.Kind, gcName(k.Kind, k.Name), k.Why, newline)
	}
	for _, app := range in.Apps {
		fmt.Fprintf(std.Stdout, "kept application %s: never removed here%s", app, newline)
	}
	for _, r := range in.Refused { // the person decides: it holds the only copy of that work
		fmt.Fprintf(std.Stdout, "kept work of a refused turn %s %s: never removed here; to look at it: docker cp %s:%s <folder>; to remove it: docker rm --force --volumes %s%s", r.Name, r.Size, r.ID, openimage.ProjectDir, r.ID, newline)
	}
	var freed uint64
	failed := 0
	for _, item := range plan.Remove {
		what := fmt.Sprintf("%s %s", item.Kind, gcName(item.Kind, item.Name))
		if item.Kind == "image" {
			what += fmt.Sprintf(" (%s, %d days old)", humanBytes(item.Bytes), int(item.Age.Hours()/24))
		}
		if !opt.Apply {
			fmt.Fprintf(std.Stdout, "would remove %s%s", what, newline)
			freed += item.Bytes
			continue
		}
		cmd := docker("image", "rm", item.Name)
		if item.Kind == "volume" {
			cmd = docker("volume", "rm", item.Name)
		}
		if res, err := env.Runner.Run(ctx, cmd); err != nil || res.Exit != 0 {
			fmt.Fprintf(std.Stdout, "failed %s: %s%s", what, lastLine(res.Stderr), newline)
			failed++
			continue
		}
		fmt.Fprintf(std.Stdout, "removed %s%s", what, newline)
		freed += item.Bytes
	}
	if !opt.Apply {
		fmt.Fprintf(std.Stdout, "gc: dry run, %d objects would go (%s of images); nothing was removed; next: add --apply%s", len(plan.Remove), humanBytes(freed), newline)
		return nil
	}
	fmt.Fprintf(std.Stdout, "gc: %d objects removed, %d failed (%s of images freed)%s", len(plan.Remove)-failed, failed, humanBytes(freed), newline)
	if failed > 0 {
		return fmt.Errorf("%d objects could not be removed", failed)
	}
	return nil
}
