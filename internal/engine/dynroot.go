package engine

import (
	"path"
	"slices"
	"strings"

	"underswell/internal/product"
	"underswell/internal/toolchain"
	"underswell/internal/writepaths"
)

// nodeAtCreate is the create check of a Node task's layout. A dependency change needs the repository root as Node root.
// In a workflow of several steps every path its input lets a step write lies under the plan's Node root (a one-step
// product writes what its own gates hold). What the input declares must not move the Node root. An Angular product's
// angular.json is in that root and describes a project that the observer can run.
func nodeAtCreate(p product.Product, input []byte, pl DynPlan) error {
	fallback := "" // the second word of the observer's @node argument
	if slices.ContainsFunc(p.Tools, func(t product.Tool) bool { return t.Name == "observer-angular" }) {
		fallback = "web"
		if err := toolchain.AngularConfigRefusal(pl.AngularConfigs, pl.Root); err != nil {
			return err
		}
		if err := angularAtCreate(pl); err != nil {
			return err
		}
	}
	if on, _ := depsMode(&attempt{prod: p, task: Task{ProductInput: input}}); on && pl.Root != "" {
		return &toolchain.Refusal{What: "a dependency change outside the repository root", File: path.Join(pl.Root, "package.json"),
			Why: "the Node project is in " + pl.Root + "/, not in the repository root: a dependency change is not supported there yet"}
	}
	if p.Input == nil || p.Input.Writes == nil {
		return nil
	}
	var adds, removes []string
	for step := range p.Workflow {
		paths, err := p.Input.Writes(input, step)
		if err != nil {
			return &toolchain.Refusal{What: "the task input", File: "(the input)", Why: err.Error()}
		}
		if len(p.Workflow) > 1 {
			if err := toolchain.NodePathRefusal(pl.Root, paths); err != nil {
				return err
			}
		}
		for _, f := range paths {
			if f != writepaths.All && !strings.HasSuffix(f, "/") {
				adds = append(adds, f)
			}
		}
	}
	if p.Input.Changes != nil {
		var err error
		if adds, removes, err = p.Input.Changes(input); err != nil {
			return &toolchain.Refusal{What: "the task input", File: "(the input)", Why: err.Error()}
		}
	}
	return toolchain.NodeMoveRefusal(pl.NodeFiles, adds, removes, fallback)
}
