package engine

import (
	"context"
	"path"
	"slices"
	"strings"

	"underswell/internal/prep"
	"underswell/internal/toolchain"
)

// TreeSource names the tree a resolution reads: the project checkout or the project volume, at the task's base commit.
type TreeSource struct{ Dir, Volume, Base string }

// TreeReader reads a base commit's tree as text and never runs project code: List gives every file with its git mode
// and blob id, Read the contents of the named paths. The real one is a helper container of the core image ("through
// the existing start-tree read"); the engine only calls it.
type TreeReader interface {
	List(ctx context.Context, src TreeSource) ([]prep.File, error)
	Read(ctx context.Context, src TreeSource, paths []string) (map[string][]byte, error)
}

// DynPlan is what a resolution decides about a project, from its files alone: the build tool, the declarations
// read, the toolchain base and the extra .NET runtimes the policy gives, the JVM build tool's distribution, the
// notices and the preparation's inputs with their contents. Root is the Node install directory (toolchain.NodeRoot) and Settings
// its rendered .npmrc.
// Stubs are the empty target files cargo needs.
type DynPlan struct {
	Ecosystem string
	Requested string
	Build     toolchain.Build
	Declared  []toolchain.Declared
	Base      toolchain.Image
	Runtimes  []toolchain.Image
	Tool      toolchain.Need
	ToolSum   string
	Dist      *toolchain.Dist
	Notices   []toolchain.Notice
	Files     []prep.File
	Data      map[string][]byte
	Root      string
	Settings  string
	// AngularConfigs are the angular.json files of a Node tree (toolchain.AngularConfigs), read by the create check.
	AngularConfigs []string
	// AngularWorkspace is the angular.json of the Node root, nil when it has none.
	AngularWorkspace []byte
	// AngularManifests are the package.json files from the Node root to the top of a tree that has that angular.json.
	AngularManifests map[string][]byte
	// NodeFiles are all the listed paths of a Node tree, on which the create check applies what a task declares.
	NodeFiles []string
	// Tree are all the listed paths of a Maven tree, on which the create check finds the marker paths.
	Tree      []string
	Workspace string
	Stubs     []prep.BundleFile
	// LeftOut are the data files a Gradle preparation did not take, each with why.
	LeftOut []string
}

// layout is what a resolution takes of a tree.
type layout struct {
	build        toolchain.Build
	root         string
	inputs, want []string
	stubs        []prep.BundleFile
}

// layoutOf dispatches on the ecosystem before the JVM, .NET and Python defaults.
func layoutOf(ctx context.Context, trees TreeReader, src TreeSource, eco string, paths, top []string) (layout, error) {
	switch eco {
	case "node":
		return nodeLayout(ctx, trees, src, paths)
	case "rust":
		in, own := prep.CargoInputs(paths), slices.DeleteFunc(slices.Clone(paths), func(p string) bool {
			return strings.HasPrefix(p, "vendor/") || strings.Contains(p, "/vendor/") || strings.HasPrefix(p, "target/") || strings.HasPrefix(p, ".cargo/") || strings.Contains(p, "/.cargo/")
		})
		return layout{build: toolchain.Build{Ecosystem: eco, Tool: "cargo", File: "Cargo.lock"}, inputs: in, want: in, stubs: prep.CargoStubs(own)}, needRoot(top, "Cargo.toml", "Cargo.lock")
	case "go":
		in := prep.GoInputs(paths)
		return layout{build: toolchain.Build{Ecosystem: eco, Tool: "gomod", File: "go.mod"}, inputs: in, want: in}, needRoot(top, "go.mod")
	}
	b, err := toolchain.DetectBuild(eco, top)
	if err != nil {
		return layout{}, err
	}
	l := layout{build: b, inputs: prep.Inputs(b.Tool, paths)}
	l.want = slices.Clone(l.inputs)
	for _, p := range paths {
		if toolchain.Reads(p) && !slices.Contains(l.want, p) {
			l.want = append(l.want, p)
		}
	}
	return l, nil
}

// nodeLayout resolves the Node root by toolchain.NodeRoot, the rule the observer uses too. yarn.lock is read
// before DetectNode, which tells Yarn classic from Berry by it; the version files and .npmrc are read, never inputs. Only
// the package.json of the root and of each member and the lock file the install reads are staged: the pnpm workspace file
// is read and reduced, the lock files of other managers and of members are left out.
func nodeLayout(ctx context.Context, trees TreeReader, src TreeSource, paths []string) (layout, error) {
	dir, found, err := toolchain.NodeRoot(paths)
	if err != nil {
		return layout{}, err
	}
	if _, plain := prep.NodeIn(dir, "npm", "", ""); found && !plain {
		return layout{}, &toolchain.Refusal{What: "the Node project folder " + dir, File: path.Join(dir, "package.json"), Why: "a preparation takes folder names of letters, digits, _ and - that start with a letter or a digit: rename the folder"}
	}
	cur, names, under := ".", []string(nil), []string(nil)
	if dir != "" {
		cur = dir
	}
	for _, p := range paths {
		if dir == "" || strings.HasPrefix(p, dir+"/") {
			under = append(under, p)
			if path.Dir(p) == cur {
				names = append(names, path.Base(p))
			}
		}
	}
	if err := nodeNoLock(ctx, trees, src, dir, names); err != nil {
		return layout{}, err
	}
	if err := refuseNodeManager(dir, names); err != nil {
		return layout{}, err
	}
	yarn := ""
	if y := path.Join(dir, "yarn.lock"); slices.Contains(names, "yarn.lock") {
		m, err := trees.Read(ctx, src, []string{y})
		if err != nil {
			return layout{}, err
		}
		yarn = string(m[y])
	}
	b, err := toolchain.DetectNode(names, yarn)
	if err != nil {
		return layout{}, err
	}
	b.File = path.Join(dir, b.File)
	staged := slices.DeleteFunc(prep.NodeInputs(under), func(p string) bool { return path.Base(p) != "package.json" && p != b.File })
	l := layout{build: b, root: dir, inputs: staged}
	l.want = slices.Clone(l.inputs)
	for _, n := range []string{".nvmrc", ".node-version", ".npmrc", "pnpm-workspace.yaml", "angular.json"} {
		if slices.Contains(names, n) {
			l.want = append(l.want, path.Join(dir, n))
		}
	}
	return l, nil
}

// nodeNoLock refuses a root without any lock file by the package manager its package.json pins, read before the lock check so the
// advice names the right tool: a pin of pnpm or Yarn is refused by name while those are closed, and the lock file to commit is
// the pinned manager's (npm's when nothing is pinned and pnpm and Yarn are closed). A package.json that cannot be read gives the
// plain lock-file refusal. The pin comes before the refusal of a pnpm workspace file: a lockless project that pins another manager
// is told that manager's lock file, and one with no pin and a pnpm workspace file is refused as a pnpm project while those are closed.
func nodeNoLock(ctx context.Context, trees TreeReader, src TreeSource, dir string, names []string) error {
	for _, l := range []string{"npm-shrinkwrap.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock"} {
		if slices.Contains(names, l) {
			return nil
		}
	}
	pm := ""
	if pkg := path.Join(dir, "package.json"); slices.Contains(names, "package.json") {
		if m, err := trees.Read(ctx, src, []string{pkg}); err == nil {
			ds, _ := toolchain.ReadNode(pkg, m[pkg])
			for _, d := range ds {
				if d.What == "package-manager" {
					n, _, _ := strings.Cut(strings.TrimSpace(d.Value), "@")
					pm = strings.ToLower(n)
					if !nodeLaterManagersOpen && (pm == "pnpm" || pm == "yarn") {
						return toolchain.NodeLaterManager(map[string]string{"pnpm": "pnpm", "yarn": "Yarn"}[pm], pkg, d.Line)
					}
				}
			}
		}
	}
	if pm == "" && !nodeLaterManagersOpen {
		if err := refuseNodeManager(dir, names); err != nil {
			return err
		}
		pm = "npm"
	}
	if pm == "" {
		return nil
	}
	return toolchain.NodeNoLock(pm)
}

// nodeLaterManagers are the files that name a package manager this release does not prepare for: pnpm and Yarn projects
// are refused by name before any preparation, as not supported yet. The pnpm and Yarn readers stay in the code but
// nothing in a preparation reaches them.
var nodeLaterManagers = [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"pnpm-workspace.yaml", "pnpm"}, {"yarn.lock", "Yarn"}}

// nodeLaterManagersOpen opens the pnpm and Yarn readers for their own checks; nothing in a build sets it, so no
// preparation reaches them until pnpm and Yarn are supported.
var nodeLaterManagersOpen = false

// refuseNodeManager refuses a root that has a pnpm or Yarn file, before the lock is read or anything is staged.
func refuseNodeManager(dir string, names []string) error {
	if nodeLaterManagersOpen {
		return nil
	}
	for _, m := range nodeLaterManagers {
		if slices.Contains(names, m[0]) {
			return toolchain.NodeLaterManager(m[1], path.Join(dir, m[0]), 0)
		}
	}
	return nil
}

// needRoot refuses a root without the files a preparation reads.
func needRoot(top []string, files ...string) error {
	for _, f := range files {
		if !slices.Contains(top, f) {
			return &toolchain.Refusal{What: "a " + f, File: f, Why: "the preparation fetches exactly what the project locks: commit " + strings.Join(files, " and ") + " at the root"}
		}
	}
	return nil
}
