package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const deliverRole = "project-deliver"

// deliverCmd is the delivery container: one run of uw-deliver in the application image, the
// recipe's hardening, no network, the project volume read-only and the folder, its only writable
// mount; only it and the composition's watch ever get the folder. Uid 0 is the account under its
// rootless daemon. The bind is by --mount, which refuses a folder that is gone where --volume would
// create it. DAC_READ_SEARCH lets uid 0 read the volume's refs, which the landing writes 0600 as
// uid 10002 (2a acceptance).
func deliverCmd(m Images, p Registration) Cmd {
	r := recipe{project: p, image: m.App}
	return r.run(false, deliverRole, "--user=0:0", "--cap-add=DAC_READ_SEARCH", r.mount(true), "--mount=type=bind,source="+p.Folder+",target=/folder",
		"--entrypoint=uw-deliver", m.App, "--ref="+p.Ref)
}

// projectDeliver is the watch's delivery by hand: the landed commits of the registered branch
// go to the folder now, and it says what became of the branch. The other direction is
// underswell project sync.
func projectDeliver(ctx context.Context, std IO, env Env) error {
	if err := env.Images.Check(); err != nil {
		return err
	}
	project, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	if !registered {
		return errors.New("no project is registered: run underswell project add [NAME] FOLDER first")
	}
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	res, err := env.Runner.Run(ctx, deliverCmd(env.Images, project))
	if err != nil {
		return fmt.Errorf("docker could not be run: %w", err)
	}
	if res.Exit != 0 {
		return fmt.Errorf("the delivery stopped (exit %d) and the branch %s was not moved: %s", res.Exit, project.Ref, lastLine(res.Stderr))
	}
	line := strings.TrimSpace(res.Stdout)
	said, next, err := describeDelivery(project, line)
	if err != nil {
		return err
	}
	fmt.Fprintln(std.Stdout, "delivered: the landed commit "+strings.Fields(line)[1]+" is in "+project.Folder+" as refs/underswell/"+project.Ref[len("refs/heads/"):])
	fmt.Fprintln(std.Stdout, said)
	if next != "" {
		fmt.Fprintln(std.Stdout, "     next: "+next)
	}
	return nil
}
