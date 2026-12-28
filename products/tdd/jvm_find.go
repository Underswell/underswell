package tdd

import (
	"maps"
	"slices"
	"strings"
)

// jvmFinder locates a class's test file: the file by its name in the pre-run listing, else the one source of its
// module that declares it, by its package line and class name. None, several or a source of the module that is not
// readable is a problem of the file by name, so that class is never credited to another file.
func jvmFinder(tree []string, sources map[string]jvmSource, root, ext string) jvmLocate {
	present := map[string]bool{}
	for _, f := range tree {
		present[f] = true
	}
	return func(module, class, named string) (string, string, error) {
		if present[named] {
			return named, "", nil
		}
		outer, _, _ := strings.Cut(class, "$")
		var found, unread []string
		for _, f := range slices.Sorted(maps.Keys(sources)) {
			if m, ok := jvmModule(f, root); !ok || m != module {
				continue
			}
			if err := sources[f].err; err != nil {
				return "", "", err
			}
			classes, err := jvmDeclared(string(sources[f].raw), ext == ".kt")
			if err != nil {
				unread = append(unread, f+" ("+err.Error()+")")
			}
			if slices.Contains(classes, outer) {
				found = append(found, f)
			}
		}
		switch {
		case len(unread) != 0:
			return named, "class " + outer + " cannot be placed, a test file is not readable: " + strings.Join(unread, ", "), nil
		case len(found) == 1:
			return found[0], "", nil
		case len(found) == 0:
			return named, "the test file " + named + " was not in the tree before the run, and no " + ext + " file under " +
				module + root + " declares class " + outer, nil
		}
		return named, "class " + outer + " is declared in more than one test file: " + strings.Join(found, ", "), nil
	}
}
