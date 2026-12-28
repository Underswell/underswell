package prep

import (
	"context"
	"errors"
	"io"

	"underswell/internal/toolchain"
)

// store clears the tool's place in the tools volume, streams the unpacked tree into it and writes the marker last, so a
// tool with a marker is a whole one. The tar and rm are the core image's, run as root with no capability and no network.
func (t *Tools) store(ctx context.Context, d toolchain.Dist, tree, sum string) error {
	fail := func(what string) error {
		return errors.New("prep: the tools step of " + d.Tool + " " + d.Version + ": " + what)
	}
	run := func(in io.Reader, entry string, args ...string) error {
		a := append([]string{"run", "--rm", "-i", "--user=0:0", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
			"--entrypoint=" + entry, mount(ToolsVolume, "/t", "", true), t.CoreImage}, args...)
		res, err := t.Docker.Run(ctx, in, a...)
		if err != nil || res.ExitCode != 0 {
			return fail("docker " + entry + " failed")
		}
		return nil
	}
	sub := ToolSubpath(d)
	if err := run(nil, "rm", "-rf", "/t/"+sub, "/t/"+sub+".sha256"); err != nil {
		return err
	}
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(writeTree(pw, tree, sub, sum)) }()
	err := run(pr, "tar", "-x", "-C", "/t")
	pr.CloseWithError(err)
	return err
}
