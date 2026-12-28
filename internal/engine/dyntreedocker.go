package engine

import (
	"context"
	"errors"
	"strings"

	"underswell/internal/prep"
	"underswell/internal/sandbox"
	"underswell/internal/sourcedriver"
)

// treeRunner is the sandbox engine's tree read (sandbox.Engine.ReadTree).
type treeRunner interface {
	ReadTree(ctx context.Context, req sandbox.TreeReadRequest) ([]byte, error)
}

// DockerTrees is the engine's TreeReader: it reads a project volume's base commit through uw-target-read in tree mode,
// a single-use read-only container with no network.
type DockerTrees struct {
	Reader   treeRunner
	Instance string
}

// List gives every regular file of the base commit with its mode and blob.
func (t DockerTrees) List(ctx context.Context, src TreeSource) ([]prep.File, error) {
	out, err := t.read(ctx, src, nil)
	if err != nil {
		return nil, err
	}
	var files []prep.File
	for len(out) > 0 {
		line, rest, _ := strings.Cut(string(out), string(rune(10)))
		f := strings.SplitN(line, " ", 3)
		if len(f) != 3 || !sourcedriver.ValidTreePath(f[2]) {
			return nil, errors.New("engine: the tree listing has a line that is not <mode> <blob> <path>")
		}
		files = append(files, prep.File{Mode: f[0], Blob: f[1], Path: f[2]})
		out = []byte(rest)
	}
	return files, nil
}

// Read gives the content of the named files that the base commit has, at most MaxTreePaths a container.
func (t DockerTrees) Read(ctx context.Context, src TreeSource, paths []string) (map[string][]byte, error) {
	got := map[string][]byte{}
	for len(paths) > 0 {
		n := min(len(paths), sourcedriver.MaxTreePaths)
		out, err := t.read(ctx, src, paths[:n])
		if err != nil {
			return nil, err
		}
		if err := parseBlobs(out, paths[:n], got); err != nil {
			return nil, err
		}
		paths = paths[n:]
	}
	return got, nil
}

func (t DockerTrees) read(ctx context.Context, src TreeSource, paths []string) ([]byte, error) {
	if src.Volume == "" {
		return nil, errors.New("engine: the tree reader reads a project volume, and the task names none")
	}
	return t.Reader.ReadTree(ctx, sandbox.TreeReadRequest{Instance: t.Instance, ProjectVolume: src.Volume, Base: src.Base, Paths: paths})
}
