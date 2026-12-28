package tdd

import (
	"fmt"
	"path"
	"slices"

	"underswell/internal/toolchain"
)

// observerChooseNg makes the runner step "ng test" when angular.json of the run's folder says so (toolchain.AngularRunner,
// the rule of the create check), and gives nil when the run stays as it is.
func observerChooseNg(a *ObserverArgs, sys ObserverSystem, root string, tree []string) (*observerNg, []VitestFile) {
	file := path.Join(a.RunDir, "angular.json")
	if a.Ng == nil || !slices.Contains(tree, file) {
		return nil, nil
	}
	fail := func(format string, args ...any) (*observerNg, []VitestFile) {
		return nil, []VitestFile{{Path: observerPackage, Error: fmt.Sprintf(format, args...)}}
	}
	raw, err := sys.ReadFile(path.Join(root, file))
	if err != nil {
		return fail("cannot read %s: %v", file, err)
	}
	installed := func(name string) string {
		manifest, err := sys.ReadFile(path.Join("/node_modules", name, "package.json"))
		if err != nil {
			return ""
		}
		return toolchain.AngularPackageVersion(manifest)
	}
	manifests := map[string][]byte{}
	for _, name := range toolchain.AngularManifestFiles(tree, a.RunDir) {
		if manifests[name], err = sys.ReadFile(path.Join(root, name)); err != nil {
			return fail("cannot read %s: %v", name, err)
		}
	}
	vitest := toolchain.AngularVitestConfig(tree, a.RunDir, installed("vitest"))
	ng, err := toolchain.AngularRunner(file, raw, tree, vitest, installed, manifests)
	if err != nil {
		return fail("%v", err)
	}
	if !ng {
		return nil, nil
	}
	a.Steps = slices.Clone(a.Steps)
	a.Steps[a.Runner] = ObserverStep{Name: "test", Argv: a.Ng}
	return &observerNg{}, nil
}
