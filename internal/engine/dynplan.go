package engine

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"slices"

	"underswell/internal/evidence"
	"underswell/internal/prep"
	"underswell/internal/toolchain"
)

// ecoTools are the build tools of each ecosystem a dynamic preparation supports: the one routing of a resolution, its
// recipe and the verifier's record check. Any other name is refused, never taken for Python.
var ecoTools = map[string][]string{
	"jvm": {"maven", "gradle"}, "dotnet": {"dotnet"}, "python": {"uv", "poetry", "pdm", "pipenv", "requirements", "unlocked"},
	"node": {"npm", "pnpm", "yarn", "yarn-berry"}, "rust": {"cargo"}, "go": {"gomod"},
}

func unsupported(eco string) error {
	return &toolchain.Refusal{What: "the ecosystem " + eco, File: "(the product)", Why: "a dynamic preparation supports jvm, dotnet, python, node, rust and go only"}
}

// RecordRefusal is the verifier's check of a recorded preparation: an ecosystem not prepared here, or a build tool that is
// not its ecosystem's, is refused by name instead of getting no mounts.
func RecordRefusal(dep evidence.DependencyPreparation) error {
	if !slices.Contains(ecoTools[dep.Ecosystem], dep.BuildTool) {
		return fmt.Errorf("engine: the recorded preparation %s names the ecosystem %q with the build tool %q, which this engine does not prepare", dep.Key, dep.Ecosystem, dep.BuildTool)
	}
	return nil
}

// PlanFor resolves the project whose tree is src against the policy: it detects the build tool, reads every file a
// reader takes and every input, then asks the policy for the base. Any refusal is a *toolchain.Refusal naming what,
// file and line, before a model token is spent.
func PlanFor(ctx context.Context, pol *toolchain.Policy, trees TreeReader, src TreeSource, eco string) (DynPlan, error) {
	if ecoTools[eco] == nil {
		return DynPlan{}, unsupported(eco)
	}
	list, err := trees.List(ctx, src)
	if err != nil {
		return DynPlan{}, fmt.Errorf("engine: the tree of %s: %w", src.Base, err)
	}
	var paths, top []string
	for _, f := range list {
		paths = append(paths, f.Path)
		if path.Dir(f.Path) == "." {
			top = append(top, f.Path)
		}
	}
	lay, err := layoutOf(ctx, trees, src, eco, paths, top)
	if err != nil {
		return DynPlan{}, err
	}
	if lay.build.Tool == "maven" {
		if err := markerDirectory(paths); err != nil {
			return DynPlan{}, err
		}
	}
	data, err := trees.Read(ctx, src, lay.want)
	if err != nil {
		return DynPlan{}, fmt.Errorf("engine: reading the build files of %s: %w", src.Base, err)
	}
	pl := DynPlan{Ecosystem: eco, Build: lay.build, Root: lay.root, Stubs: lay.stubs, Data: map[string][]byte{}}
	for _, p := range lay.want {
		raw, ok := data[p]
		if !ok {
			return DynPlan{}, fmt.Errorf("engine: the tree reader gave no content for %s", p)
		}
		if slices.Contains(lay.inputs, p) {
			pl.Data[p] = raw
		}
		if eco == "node" && p == path.Join(lay.root, ".npmrc") {
			pl.Settings, _ = prep.NpmConfig(string(raw))
		}
		ds, err := declare(eco, p, raw)
		if err != nil {
			return DynPlan{}, err
		}
		pl.Declared = append(pl.Declared, ds...)
		if eco == "node" {
			if err := nodeCheck(&pl, p, raw); err != nil {
				return DynPlan{}, err
			}
		}
	}
	if lay.build.Tool == "gradle" {
		added, left, err := addedData(ctx, trees, src, paths, lay.inputs, data)
		if err != nil {
			return DynPlan{}, err
		}
		for p, raw := range added {
			pl.Data[p] = raw
			lay.inputs = append(lay.inputs, p)
		}
		pl.LeftOut = left
	}
	if eco == "rust" {
		if err := rustSources(pl.Data); err != nil {
			return DynPlan{}, err
		}
	}
	if eco == "go" {
		if err := goSources(pl.Data); err != nil {
			return DynPlan{}, err
		}
	}
	for _, f := range list {
		if slices.Contains(lay.inputs, f.Path) {
			pl.Files = append(pl.Files, f)
		}
	}
	if lay.build.Tool == "maven" {
		pl.Tree = paths
	}
	if eco == "node" {
		pl.AngularConfigs, pl.NodeFiles = toolchain.AngularConfigs(paths), paths
		pl.AngularWorkspace = data[path.Join(lay.root, "angular.json")]
		if pl.AngularWorkspace != nil {
			if pl.AngularManifests, err = angularManifests(ctx, trees, src, paths, lay.root); err != nil {
				return DynPlan{}, err
			}
		}
	}
	if err := pl.choose(pol); err != nil {
		return pl, err
	}
	return pl, PinRefusal(pol, pl)
}

// declare gives the versions a file declares. A go.mod is read with its tabs as spaces: ReadGo takes spaces only and
// would skip a toolchain line written with a tab, so its patch would never be checked. The .NET files of another
// ecosystem's project are requested with its build files, but their declarations are not read: they refuse and name
// nothing there.
func declare(eco, file string, raw []byte) ([]toolchain.Declared, error) {
	if eco != "dotnet" && toolchain.OfDotnet(file) {
		return nil, nil
	}
	switch eco {
	case "node":
		return toolchain.ReadNode(file, raw)
	case "rust":
		return toolchain.ReadRust(file, raw)
	case "go":
		if path.Base(file) != "go.mod" {
			return nil, nil
		}
		return toolchain.ReadGo(file, bytes.ReplaceAll(raw, []byte(string(rune(9))), []byte(" ")))
	}
	return toolchain.Read(file, raw)
}
