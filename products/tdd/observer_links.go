package tdd

import (
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
)

// The prepared packages stand at /node_modules. Node finds them there by walking up, but a path written from the
// project's folder (node_modules/bootstrap/dist/... in angular.json, in an @import or in an import) does not. So in the
// run's copy the run folder gets a real node_modules holding one link per package: the real path stays
// /node_modules/<package>, so there is normally one instance, and what a tool writes (.vite, .vite-temp) stays in the
// copy. Limit: preserveSymlinks with an alias to a real path can load a package twice.

const observerPackagesDir = "/node_modules"

// observerToolFolders are written by the tools that run: they begin empty in the copy, never linked.
var observerToolFolders = []string{".angular", ".cache", ".vite", ".vite-temp", ".vitest"}

// LinkPackages gives folder a node_modules with one link per prepared package.
func (ObserverHost) LinkPackages(folder string) error {
	return linkPackages(observerPackagesDir, path.Join(folder, "node_modules"))
}

// observerLinkPackages links the prepared packages into the run folder of a system that can.
func observerLinkPackages(sys ObserverSystem, folder string) error {
	l, ok := sys.(interface{ LinkPackages(string) error })
	if !ok {
		return nil
	}
	if err := l.LinkPackages(folder); err != nil {
		return fmt.Errorf("cannot link the prepared packages into node_modules: %w", err)
	}
	return nil
}

// linkPackages links every entry npm installed in from into to, a scope (@name) as a real folder of links; only the
// folders tools write into are left out. No from links nothing; a name already in to is an error.
func linkPackages(from, to string) error {
	entries, err := os.ReadDir(from)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case slices.Contains(observerToolFolders, name):
		case strings.HasPrefix(name, "@") && e.IsDir():
			err = linkScope(path.Join(from, name), path.Join(to, name))
		default:
			err = os.Symlink(path.Join(from, name), path.Join(to, name))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// linkScope makes the real folder of one scope and links each of its packages.
func linkScope(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	if err := os.Mkdir(to, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.Symlink(path.Join(from, e.Name()), path.Join(to, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
