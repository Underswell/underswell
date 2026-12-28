package toolchain

import (
	"path"
	"slices"
	"strings"
)

// AngularConfigs are the angular.json files of files that can name a project: none under a folder that is never a
// candidate.
func AngularConfigs(files []string) []string {
	var out []string
	for _, f := range files {
		if path.Base(f) == "angular.json" && !nodeExcluded(f) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// AngularConfigRefusal refuses an Angular project whose angular.json files are all outside the Node root, naming the
// paths. A tree with no angular.json is not refused. The configuration in the root is the one used: another angular.json
// elsewhere is harmless and not refused.
func AngularConfigRefusal(configs []string, root string) error {
	if len(configs) == 0 || slices.Contains(configs, path.Join(root, "angular.json")) {
		return nil
	}
	return &Refusal{"angular.json outside the Node root", configs[0], 0,
		"angular.json is " + strings.Join(configs, ", ") + " but package.json is " + path.Join(root, "package.json") + ": both must be in one folder"}
}

// NodePathRefusal refuses a path of a task outside the Node root, naming the root.
func NodePathRefusal(root string, paths []string) error {
	for _, p := range paths {
		if root != "" && !strings.HasPrefix(p, root+"/") {
			return &Refusal{"a path outside the Node root", p, 0,
				"the Node project is in " + root + "/ (" + root + "/package.json and its lock file): every path of the task must lie under it"}
		}
	}
	return nil
}

// NodeMoveRefusal refuses a task whose declared paths move the folder the observer runs in: files are the base commit's,
// adds and removes what the task declares, fallback the observer's for no candidate. The dependencies are prepared from the
// base, so the folder must be the same after the task.
func NodeMoveRefusal(files, adds, removes []string, fallback string) error {
	after := slices.DeleteFunc(slices.Concat(files, adds), func(p string) bool { return slices.Contains(removes, p) })
	before, err := NodeFolder(files, fallback)
	if err != nil {
		return err
	}
	now, err := NodeFolder(after, fallback)
	why := "after its paths it is " + nodeNamed(now)
	if err != nil {
		why = "after its paths there is none: " + err.Error()
	} else if now == before {
		return nil
	}
	return &Refusal{"a task that moves the Node root", "(the task input)", 0, "the Node root is " + nodeNamed(before) + " at the base commit; " + why}
}

// NodeFolder is the folder the observer runs in for these files: the Node root, or fallback ("" too) when there is none.
func NodeFolder(files []string, fallback string) (string, error) {
	root, found, err := NodeRoot(files)
	if !found {
		root = fallback
	}
	return root, err
}

func nodeNamed(dir string) string {
	if dir == "" {
		return "the repository root"
	}
	return dir + "/"
}
