package engine

import (
	"errors"
	"path"

	"underswell/internal/prep"
	"underswell/internal/toolchain"
)

// workspaceFile is the pnpm workspace file of the Node root, a path of the repository. Only pnpm reads it.
func workspaceFile(root string) string { return path.Join(root, "pnpm-workspace.yaml") }

// workspaceReduced is the plan stage's reading of that file: the file reduced to what the install takes, and a setting
// Underswell controls, or syntax the preparation does not read, refused by file and line before a model token is
// spent.
func workspaceReduced(file string, raw []byte) (string, error) {
	ws, err := prep.PnpmWorkspace(string(raw))
	var w *prep.WorkspaceRefusal
	if !errors.As(err, &w) {
		return ws, err
	}
	what := "a line of " + path.Base(file)
	if w.Key != "" {
		what = "the pnpm workspace setting " + w.Key
	}
	return "", &toolchain.Refusal{What: what, File: file, Line: w.Line, Why: w.Why}
}

// nodeCheck is the plan stage's check of one file a Node plan reads: the lock file the install reads is checked, a source
// that is no registry package or a missing integrity hash being refused by file and line before any container; the pnpm
// workspace file of the root is reduced and kept in the plan, never staged as the project wrote it, and each package.json
// is staged without its scripts.
func nodeCheck(pl *DynPlan, file string, raw []byte) (err error) {
	switch {
	case file == pl.Build.File:
		err = toolchain.CheckNodeLock(pl.Build.Tool, file, raw)
	case file == workspaceFile(pl.Root) && pl.Build.Tool == "pnpm":
		pl.Workspace, err = workspaceReduced(file, raw)
	case path.Base(file) == "package.json":
		var m []byte
		if m, err = prep.NodeManifest(raw); err != nil {
			var src *prep.SourceRefusal
			if errors.As(err, &src) {
				return &toolchain.Refusal{What: "the dependency " + src.Name, File: file, Line: src.Line, Why: "its spec " + toolchain.PlainSpec(src.Spec, src.Name) + " is no registry version: the install takes registry packages only"}
			}
			return &toolchain.Refusal{What: "package.json", File: file, Line: 1, Why: "it is not a JSON object: " + err.Error()}
		}
		pl.Data[file] = m
	}
	return err
}

// nodeRecipe is the recipe of a Node plan: it installs in the plan's root, with the rendered .npmrc and, for pnpm, the
// plan's reduced workspace file (read again, so that a plan that skipped the check still fails here), both laid in that
// root (NodeIn).
func nodeRecipe(pl DynPlan) (prep.Recipe, error) {
	ws := ""
	if pl.Workspace != "" {
		var err error
		if ws, err = prep.PnpmWorkspace(pl.Workspace); err != nil {
			return prep.Recipe{}, err
		}
	}
	r, ok := prep.NodeIn(pl.Root, pl.Build.Tool, pl.Settings, ws)
	if !ok {
		return prep.Recipe{}, errors.New("engine: no Node recipe for the build tool " + pl.Build.Tool + " in the root " + pl.Root)
	}
	return r, nil
}
