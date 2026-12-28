package installcli

// A history that the strict import does not take, because the folder holds only a part of it or an old
// object has a form that today's Git refuses, is cut: the project volume starts at the commit, holds its
// whole tree and names the commit in Git's own shallow file. No object enters unchecked, and the user's
// folder is only read.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	shallowPath = repoPath + "/shallow"
	// shallowNew begins the name of a new list: written outside the repository, a name per run, then renamed into it.
	shallowNew = "/destination/shallow.new"
	// cutAtMost is the longest shallow list: uw-export refuses a longer one at every landing.
	cutAtMost = 100
)

var (
	oldObject     = regexp.MustCompile(`(?m)^error: object ([0-9a-f]{40}): ([A-Za-z0-9]{1,40}): `)
	fsckRefused   = regexp.MustCompile(`(?m)^fatal: fsck error in packed object$`)
	missingObject = regexp.MustCompile(`(?m)^fatal: did not receive expected object ([0-9a-f]{40})$`)
	unreadObject  = regexp.MustCompile(`(?m)^fatal: unable to read [0-9a-f]{40}$`)
)

// producerEnded reports whether the pack's producer ended well, or only because the consumer ended before it had
// read everything: any other end is a failure of its own, and no cut answers it.
func producerEnded(from Result) bool {
	return from.Exit == 0 || from.Exit == 141 || from.Exit == 1 && lastLine(from.Stderr) == "write /dev/stdout: broken pipe"
}

// refusedHistory is why index-pack refused, for the two causes that a cut answers; empty for any other end.
func refusedHistory(from, to Result) string {
	switch {
	case to.Exit != 128 || !producerEnded(from):
	case fsckRefused.MatchString(to.Stderr):
		if m := oldObject.FindStringSubmatch(to.Stderr); m != nil {
			return "object " + m[1] + " has a form that today's Git refuses: " + m[2]
		}
		return "an object has a form that today's Git refuses"
	case missingObject.MatchString(to.Stderr):
		return "the history is not complete: object " + missingObject.FindStringSubmatch(to.Stderr)[1] + " is not there"
	}
	return ""
}

// packCut is block 5's pack of the commit alone, with its whole tree.
func (p recipe) packCut() Cmd {
	c := p.pack()
	c.Args = append(c.Args, "--shallow")
	c.Stdin = "--shallow " + p.project.BaseCommit + newline + p.project.BaseCommit + newline
	return c
}

// tool is one program of the image on the volume, with no shell.
func (p recipe) tool(stdin, readOnly bool, program string, args ...string) Cmd {
	return p.run(stdin, seedRole, append([]string{volumeUser, p.mount(readOnly), "--entrypoint=" + program, p.image}, args...)...)
}

// readShallow is the commits the volume's history is cut at; none when it has no shallow file.
func readShallow(ctx context.Context, r Runner, p recipe) ([]string, error) {
	res, err := r.Run(ctx, p.tool(false, true, "cat", shallowPath))
	switch {
	case err != nil:
		return nil, err
	case res.Exit == 1 && lastLine(res.Stderr) == "cat: "+shallowPath+": No such file or directory":
		return nil, nil
	case res.Exit != 0:
		return nil, fmt.Errorf("read the volume's shallow file: exit %d: %s", res.Exit, lastLine(res.Stderr))
	}
	list := strings.Fields(res.Stdout)
	for _, id := range list {
		if !commitPattern.MatchString(id) {
			return nil, errors.New("the volume's shallow file holds a line that is no commit: " + strconv.Quote(id))
		}
	}
	return list, nil
}

// writeShallow replaces the volume's shallow file: the old one stays whole until the rename.
func writeShallow(ctx context.Context, r Runner, p recipe, list []string) error {
	name := shallowNew + "." + rand.Text()
	write := p.tool(true, false, "tee", name)
	write.Stdin = strings.Join(list, newline) + newline
	if _, err := must(ctx, r, "write the volume's shallow file", write); err != nil {
		return err
	}
	_, err := must(ctx, r, "put the volume's shallow file in place", p.tool(false, false, "mv", name, shallowPath))
	return err
}

// cutImport brings the commit and its whole tree, without its parents, into the command to.
func cutImport(ctx context.Context, r Runner, p recipe, to Cmd) error {
	from, got, err := r.Pipe(ctx, p.packCut(), to)
	switch {
	case err != nil:
		return fmt.Errorf("the import could not be run: %w", err)
	case got.Exit == 128 && producerEnded(from) && fsckRefused.MatchString(got.Stderr):
		return fmt.Errorf("the commit %s itself cannot be copied: %s; commit a change in that folder (or any new commit, when the object is the commit), then run the command again",
			p.project.BaseCommit, refusedHistory(from, got))
	case from.Exit == 128 && unreadObject.MatchString(from.Stderr):
		return fmt.Errorf("the folder lacks objects of its own commit %s (a partial clone, or damage): git pack-objects said: %s", p.project.BaseCommit, lastLine(from.Stderr))
	case from.Exit != 0 || got.Exit != 0:
		return fmt.Errorf("the import of the commit %s failed (pack-objects %d, index-pack %d: %s)", p.project.BaseCommit, from.Exit, got.Exit, lastLine(from.Stderr+got.Stderr))
	}
	return nil
}

// seedCut is the import of a new volume that the strict import of the whole history refused for why. The
// volume is this command's own, so what the refused import left in it is removed.
func seedCut(ctx context.Context, r Runner, p recipe, why string) (string, error) {
	leftovers := p.tool(false, false, "find", repoPath+"/objects/pack", "-maxdepth", "1", "-type", "f", "-name", "tmp_pack_*", "-delete")
	left := "; the volume " + p.project.Volume() + " is left as it is: remove it (docker volume rm " + p.project.Volume() + ") before you add the project again"
	if _, err := must(ctx, r, "remove what the refused import left", leftovers); err != nil {
		return "", fmt.Errorf("%w%s", err, left)
	}
	if err := writeShallow(ctx, r, p, []string{p.project.BaseCommit}); err != nil {
		return "", fmt.Errorf("%w%s", err, left)
	}
	if err := cutImport(ctx, r, p, p.indexPack()); err != nil {
		return "", fmt.Errorf("%w%s", err, left)
	}
	return "Underswell starts at commit " + p.project.BaseCommit + "; the earlier history stays in your folder and is not copied (" + why + ")", nil
}

// addCut adds the commit to the volume's shallow list and imports it alone with its tree. The new list is proved
// first, in the scratch of the check: a refused commit leaves the volume as it was. An error of the import itself,
// after the check, is inImport; the old list is put back.
func addCut(ctx context.Context, r Runner, p recipe) (inImport bool, err error) {
	list, err := readShallow(ctx, r, p)
	if err != nil {
		return false, err
	}
	proposed := list
	if !slices.Contains(list, p.project.BaseCommit) {
		if len(list) >= cutAtMost {
			return false, fmt.Errorf("the volume's history would be cut at more than %d commits, and no task could land: add the project again", cutAtMost)
		}
		proposed = append(slices.Clone(list), p.project.BaseCommit)
	}
	if err := cutImport(ctx, r, p, p.checkCut(proposed)); err != nil {
		return false, err
	}
	if len(proposed) != len(list) {
		if err := writeShallow(ctx, r, p, proposed); err != nil {
			return false, err
		}
	}
	err = cutImport(ctx, r, p, p.indexPack())
	if err == nil || len(proposed) == len(list) {
		return err != nil, err
	}
	back := context.WithoutCancel(ctx)
	if len(list) != 0 {
		return true, errors.Join(err, writeShallow(back, r, p, list))
	}
	_, undo := must(back, r, "take the volume's shallow file away", p.tool(false, false, "find", shallowPath, "-delete"))
	return true, errors.Join(err, undo)
}
