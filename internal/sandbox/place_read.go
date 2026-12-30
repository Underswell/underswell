package sandbox

// The read of one place in the branch: is the file there, and does the way to it leave the tree.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"underswell/internal/sourcedriver"
)

// placeScript lists, in an empty repository of its own over the objects of $1, the commit $2 at every path after it.
// Each prefix is asked alone: so a link on the way is shown, and no folder's other entries are listed.
const placeScript = `set -eu
t=${TMPDIR:-/tmp}
git init -q --bare --template= "$t/place.git"
export GIT_DIR="$t/place.git" GIT_OBJECT_DIRECTORY="$1/objects" GIT_LITERAL_PATHSPECS=1
c=$2
shift 2
git cat-file -e "$c^{commit}"
for p in "$@"; do git ls-tree -z "$c" -- "$p"; done`

const placeSeconds = "30"

// PlaceReadRequest asks for File, a clean path inside the project, at Commit of the target.
type PlaceReadRequest struct {
	Instance, ProjectVolume, TargetRef, Commit, File string
}

// PlaceRead is what the commit holds there. Both false: the place is free.
type PlaceRead struct {
	There, Leaves bool // the path is in the tree; it is a link, or something on the way is not a folder
}

func prefixes(file string) (all []string) {
	for p := file; p != "." && p != "/"; p = path.Dir(p) {
		all = append(all, p)
	}
	slices.Reverse(all)
	return all
}

// placeArgs are the target read's arguments with the script in the reader's place.
func placeArgs(s TargetReadSpec, file string, check MountChecker) ([]string, error) {
	if file == "" || path.Clean(file) != file || path.IsAbs(file) || file == "." || file == ".." ||
		strings.HasPrefix(file, "../") || strings.ContainsRune(file, 0) {
		return nil, errors.New("not a clean path inside the project")
	}
	args, err := TargetReadArgs(s, check)
	if err != nil {
		return nil, err
	}
	at := slices.Index(args, "--entrypoint="+TargetReader)
	if at < 0 {
		return nil, errors.New("the target read has no entrypoint to replace")
	}
	args = append(args[:at:at], "--entrypoint=/usr/bin/timeout", s.Image, "-s", "KILL", placeSeconds,
		"/bin/sh", "-c", placeScript, "uw-place", sourcedriver.TargetReadPaths.Source, s.Base)
	return append(args, prefixes(file)...), nil
}

// ReadPlace runs the read in the target read's container: read only, no network, removed when it ends.
func (e *Engine) ReadPlace(ctx context.Context, req PlaceReadRequest) (PlaceRead, error) {
	newID := e.newReadID
	if newID == nil {
		newID = randomUUID
	}
	id, err := newID()
	if err != nil {
		return PlaceRead{}, fmt.Errorf("place read: %w", err)
	}
	spec := TargetReadSpec{ReadID: id, Instance: req.Instance, Image: e.Image, ProjectVolume: req.ProjectVolume,
		TargetRef: req.TargetRef, Base: req.Commit}
	args, err := placeArgs(spec, req.File, e.Checker)
	if err != nil {
		return PlaceRead{}, fmt.Errorf("place read: %w", err)
	}
	limit := e.readTimeout
	if limit == 0 {
		limit = TargetReadTimeout
	}
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := e.requireFreeNames(limited, []struct{ kind, name string }{{"container", spec.ContainerName()}}); err != nil {
		return PlaceRead{}, fmt.Errorf("place read: %w", err)
	}
	out, runErr := e.Docker.RunCapped(limited, nil, sourcedriver.DiagnosticCap, args...)
	ended := limited.Err()
	cancel()
	rmErr := e.removeRead(ctx, id)
	res, err := placeResult(out, errors.Join(runErr, ended), req.File)
	if err != nil || rmErr != nil {
		return PlaceRead{}, errors.Join(err, rmErr)
	}
	return res, nil
}

// placeResult reads ls-tree's records. Any other end than 0, or output that was cut, is an error.
func placeResult(out Capped, runErr error, file string) (res PlaceRead, err error) {
	switch {
	case runErr != nil:
		return res, fmt.Errorf("place read: the container did not run: %w", runErr)
	case out.StdoutTotal > sourcedriver.DiagnosticCap:
		return res, fmt.Errorf("place read: output truncated past %d bytes", sourcedriver.DiagnosticCap)
	case out.ExitCode != 0:
		return res, fmt.Errorf("place read: exit %d", out.ExitCode)
	}
	records := strings.Split(string(out.Stdout), "\x00")
	if records[len(records)-1] != "" {
		return res, errors.New("place read: the last record is cut")
	}
	way := prefixes(file)
	for _, r := range records[:len(records)-1] {
		meta, name, ok := strings.Cut(r, "\t")
		mode, _, spaced := strings.Cut(meta, " ")
		switch {
		case !ok || !spaced || !slices.Contains(way, name):
			return PlaceRead{}, errors.New("place read: a record that was not asked for")
		case name == file:
			res.There = true
			res.Leaves = res.Leaves || mode == "120000" || mode == "160000"
		case mode != "040000":
			res.Leaves = true
		}
	}
	return res, nil
}
