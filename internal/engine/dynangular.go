package engine

import (
	"context"
	"fmt"
	"path"
	"slices"

	"underswell/internal/toolchain"
)

// angularAtCreate refuses an Angular project that the observer cannot run, by the rule the observer uses, with
// the versions of the lock file. A root with no angular.json is not refused.
func angularAtCreate(pl DynPlan) error {
	file := path.Join(pl.Root, "angular.json")
	if !slices.Contains(pl.NodeFiles, file) {
		return nil
	}
	locked := toolchain.AngularLocked(pl.Data[pl.Build.File])
	_, err := toolchain.AngularRunner(file, pl.AngularWorkspace, pl.NodeFiles, toolchain.AngularVitestConfig(pl.NodeFiles, pl.Root, locked("vitest")),
		locked, pl.AngularManifests)
	return err
}

// angularManifests reads the package.json files whose names the CLI could be taken from; they are read, never inputs.
func angularManifests(ctx context.Context, trees TreeReader, src TreeSource, paths []string, root string) (map[string][]byte, error) {
	names := toolchain.AngularManifestFiles(paths, root)
	data, err := trees.Read(ctx, src, names)
	if err != nil {
		return nil, fmt.Errorf("engine: reading the package files of %s: %w", src.Base, err)
	}
	for _, name := range names {
		if _, ok := data[name]; !ok {
			return nil, fmt.Errorf("engine: the tree reader gave no content for %s", name)
		}
	}
	return data, nil
}
