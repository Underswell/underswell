//go:build !windows

package main

import (
	"fmt"
	"path/filepath"
	"syscall"
)

// runSeams is what the run verb reads from the machine and does to it. The helper uses the real
// ones; a check replaces them. The lookup of a program on a PATH is lookIn of the pins verb: one
// function judges the PATH of the helper's own process and the PATH of a step alike.
type runSeams struct {
	resolve  func(string) (string, error)
	lookPath func(path, name string) (string, error)
	fdPath   func(fd int) (string, error)
	exec     func(program string, argv, env []string) error
}

var runOS = runSeams{resolve: filepath.EvalSymlinks, lookPath: lookIn, fdPath: fdPathOf, exec: syscall.Exec}

// confineValues finds the five parameters of the profile for this run: WS the workspace, which must
// be a real path, TC the toolchain that holds the swift on the step's PATH (the rule of the pins
// verb), CLT the Command Line Tools, OUT and ERR the real paths of descriptors 1 and 2, the step's
// two log files. A value it cannot find is an error: the run never goes unconfined.
func confineValues(cwd string, cmd command, seams runSeams) (map[string]string, error) {
	resolved, err := seams.resolve(cwd)
	if err != nil {
		return nil, err
	}
	if resolved != cwd {
		return nil, fmt.Errorf("workspace %q is not a real path (%s)", cwd, resolved)
	}
	host := pinHost{
		getenv:   func(string) string { return "" },
		lookPath: func(name string) (string, error) { return seams.lookPath(stepPath(cmd), name) },
		resolve:  seams.resolve,
	}
	toolchain, err := pinRoot(host, "toolchain")
	if err != nil {
		return nil, fmt.Errorf("toolchain: %w", err)
	}
	values := map[string]string{"WS": cwd, "TC": toolchain, "CLT": cltRoot}
	for _, log := range []struct {
		name string
		fd   int
	}{{"OUT", 1}, {"ERR", 2}} {
		path, err := seams.fdPath(log.fd)
		if err != nil {
			return nil, fmt.Errorf("log file %s: %w", log.name, err)
		}
		values[log.name] = path
	}
	return values, nil
}
