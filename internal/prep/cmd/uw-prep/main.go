// Command uw-prep is the entrypoint of a dependency preparation's container (5.5): it reads the bundle on its standard
// input, copies the read-only inputs (its one argument) to /tmp/uw/work, writes the rendered files mode 0600 under
// /tmp/uw/, runs the recipe's argv in the work copy with the bundle's environment over the image's, hides every
// credential form in both output streams, and exits with the recipe's exit code. A refused bundle, or a copy or a file
// that fails, exits 2 before anything runs. After a recipe that succeeded, it lays the cache in /out out by the
// bundle's Keep and Drop (prep.Finish) and makes the bundle's Dirs exist (prep.EnsureDirs); a finish that fails exits
// 2. With the arguments fetch-tool TOOL VERSION ARCHIVE it is the tools fetcher instead (prep.RunFetchTool): it reads
// no input and streams the distribution, through the tools proxy of its network, to its standard output.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"underswell/internal/prep"
	"underswell/internal/textenv"
)

// maxBundle bounds the standard input: a bundle holds an argv, an environment and a few configuration files.
const maxBundle = 4 << 20

func main() { os.Exit(run(os.Stdin, os.Stdout, os.Stderr, os.Args[1:], "/tmp/uw")) }

// run is uw-prep with its streams, its arguments and its root, /tmp/uw in the container, given.
func run(stdin io.Reader, stdout, stderr io.Writer, args []string, root string) int {
	fail := func(err error) int {
		fmt.Fprintln(stderr, "uw-prep:", err)
		return 2
	}
	if len(args) == 4 && args[0] == "fetch-tool" {
		// RunFetchTool gives its own run a deadline.
		if err := prep.RunFetchTool(context.Background(), stdout, args[1], args[2], args[3]); err != nil {
			return fail(err)
		}
		return 0
	}
	if len(args) != 1 {
		return fail(errors.New("usage: uw-prep INPUTS < BUNDLE, or uw-prep fetch-tool TOOL VERSION ARCHIVE"))
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, maxBundle+1))
	if err == nil && len(raw) > maxBundle {
		err = errors.New("the bundle is larger than 4 MiB")
	}
	if err != nil {
		return fail(err)
	}
	b, r, err := prep.DecodeBundle(raw)
	if err != nil {
		return fail(err)
	}
	work := filepath.Join(root, "work")
	if err := prep.CopyInputs(args[0], work); err != nil {
		return fail(err)
	}
	for _, f := range b.Files {
		if err := writePrivate(filepath.Join(root, strings.TrimPrefix(f.Path, "/tmp/uw/")), f.Content); err != nil {
			return fail(err)
		}
	}
	out, errs := &prep.LineRedactor{W: stdout, R: r}, &prep.LineRedactor{W: stderr, R: r}
	var before map[string]string
	if b.Check == "go" {
		if before, err = prep.GoSnapshot(work); err != nil {
			return fail(err)
		}
	}
	cmd := exec.Command(b.Argv[0], b.Argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = work, slices.Concat(os.Environ(), textenv.Vars(), b.Env), out, errs
	err = cmd.Run()
	out.Flush()
	errs.Flush()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return max(exit.ExitCode(), 1)
	case err != nil:
		return fail(err)
	default:
		if err := after(b, work, before, out); err != nil {
			return fail(err)
		}
	}
	return 0
}

// after is what runs once the recipe succeeded: the recipe's check (a Go download changes no module file and supplies
// only modules go.sum names, or modules it names only the go.mod of, which are removed and named on out; the cache it reads is opened through no link and read by the descriptors of that walk), then the layout of the cache and the directories the mounts need. A failed check refuses.
func after(b prep.Bundle, work string, before map[string]string, out io.Writer) error {
	if b.Check == "go" {
		left, err := prep.GoVerifyIn(work, outDir, goModCache, before)
		if err != nil {
			return err
		}
		if len(left) > 0 {
			fmt.Fprintln(out, "uw-prep:", prep.GoDroppedNotice(left))
		}
	}
	if len(b.Keep) > 0 {
		if err := prep.Finish(outDir, b.Keep, b.Drop); err != nil {
			return err
		}
	}
	return prep.EnsureDirs(outDir, b.Dirs)
}

// goModCache is the Go module cache below /out, which GoVerifyIn reads: no component of it is a link.
const goModCache = "modseed/pkg/mod"

// outDir is the cache volume's mount in the preparation's container.
var outDir = "/out"

// writePrivate writes a rendered file mode 0600, in directories of mode 0700 when it creates them.
func writePrivate(p, content string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		return err
	}
	return os.Chmod(p, 0o600)
}
