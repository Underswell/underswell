package tdd

import (
	"bytes"
	"io"
	"path"
	"slices"
	"strings"
)

// crossTargetVet is go vet with the checks go test runs (go help test): a cross-target is held to the test step's bar,
// every package type-checked with its test files.
var crossTargetVet = strings.Fields("vet -atomic -bools -buildtag -directive -errorsas -ifaceassert -nilfunc -printf -stdversion -stringintconv -tests")

// observerCrossTargets runs after a test step that exited 0: at root, under each GOOS crossTargets finds, with
// CGO_ENABLED=0 and the test step's own go, go vet of the packages crossTargetPackages keeps. Each GOOS whose list or
// vet fails or does not run, or a tree it cannot read, is a failed package on stdout and the driver exits 1. A tree
// that names none runs nothing.
func observerCrossTargets(a ObserverArgs, sys ObserverSystem, root string, tree []string, stdout, stderr io.Writer) int {
	goos, err := crossTargets(sys, root, tree)
	if err != nil {
		return crossTargetFail(stdout, []VitestFile{crossTargetFile("?", "cannot read the tree: "+err.Error())})
	}
	goBin := ""
	if k := slices.IndexFunc(a.Steps[a.Runner].Argv, func(w string) bool { return path.Base(w) == "go" }); k >= 0 {
		goBin = a.Steps[a.Runner].Argv[k]
	}
	var failed []VitestFile
	for _, g := range goos {
		if goBin == "" {
			failed = append(failed, crossTargetFile(g, "the test step runs no go command"))
			continue
		}
		env := []string{"/usr/bin/env", "GOOS=" + g, "GOARCH=" + crossTargetArch[g], "CGO_ENABLED=0", goBin}
		pkgs, err := crossTargetPackages(sys, root, tree, g, env, stderr)
		if err != nil {
			failed = append(failed, crossTargetFile(g, "go list did not run: "+err.Error()))
			continue
		}
		if len(pkgs) == 0 {
			continue
		}
		var out bytes.Buffer
		w := io.MultiWriter(stderr, &out)
		code, err := sys.Run(root, append(append(env, crossTargetVet...), pkgs...), w, w)
		switch {
		case err != nil:
			failed = append(failed, crossTargetFile(g, "go vet did not run: "+err.Error()))
		case code != 0:
			failed = append(failed, crossTargetFile(g, crossTargetLine(out.String(), code)))
		}
	}
	if len(failed) != 0 {
		return crossTargetFail(stdout, failed)
	}
	return 0
}
