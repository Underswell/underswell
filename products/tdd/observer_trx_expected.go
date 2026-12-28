package tdd

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// observerExpected gives the outputs whose reports the run needs, lower-cased dll path to .csproj: a regular dll, new or
// changed since before, named as a test project, beside a regular testhost.dll, in a directory that project owns
// (observerOwners) or that no project owns, unless it is a copy of the project's own output. Own outputs are its new or
// changed dlls outside obj/, beside a host or in its usual place. A name that two .csproj bear is refused.
func observerExpected(sys ObserverSystem, root string, tree []string, before map[string]string) (map[string]string, error) {
	files, err := sys.Files(root)
	if err != nil {
		return nil, err
	}
	all, named, tests := observerNamed(tree)
	var dlls []string
	hosts := map[string]bool{}
	for _, f := range files {
		if !strings.HasSuffix(f, ".dll") {
			continue
		}
		regular, err := sys.Regular(path.Join(root, f))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if regular {
			dlls = append(dlls, f)
			hosts[path.Dir(f)] = hosts[path.Dir(f)] || path.Base(f) == "testhost.dll"
		}
	}
	type dll struct{ file, project, bytes string }
	var found []dll
	own := map[string][]string{} // a project's own real outputs
	for _, f := range dlls {
		base := strings.TrimSuffix(path.Base(f), ".dll")
		name := strings.ToLower(base)
		host := hosts[path.Dir(f)]
		if tests[name] == 0 || !host && !observerUsual(f, named[name][0], all) {
			continue
		}
		raw, err := sys.ReadFile(path.Join(root, f))
		if err != nil {
			return nil, err
		}
		if was, ok := before[f]; ok && was == string(raw) {
			continue
		}
		if _, one := observerOneProject(named, base); host && !one {
			_, n := observerMatches(named, base)
			return nil, fmt.Errorf("%s: the assembly name matches %d test projects among the C# projects of that name, %s",
				f, n, strings.Join(named[name], ", "))
		}
		d := dll{f, named[name][0], string(raw)}
		if host {
			found = append(found, d)
		}
		inside := strings.Split(strings.TrimPrefix(f, path.Dir(d.project)+"/"), "/")
		if slices.Contains(observerOwners(path.Dir(f), all), d.project) && !slices.Contains(inside, "obj") {
			own[d.project] = append(own[d.project], d.bytes)
		}
	}
	expected := map[string]string{}
	for _, d := range found {
		owners := observerOwners(path.Dir(d.file), all)
		if len(owners) > 0 && !slices.Contains(owners, d.project) || len(owners) == 0 && slices.Contains(own[d.project], d.bytes) {
			continue
		}
		key := strings.ToLower(path.Join(root, d.file))
		if _, ok := expected[key]; ok {
			return nil, fmt.Errorf("two test assemblies differ only in the case of their path: %s", key)
		}
		expected[key] = d.project
	}
	return expected, nil
}
