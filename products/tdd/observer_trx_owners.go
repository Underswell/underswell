package tdd

import (
	"path"
	"slices"
	"strings"
)

// observerOwners gives the .csproj files that own the output directory dir: those named <project> for the SDK's
// artifacts/bin/<project> layout, else those of the deepest project directory that holds dir; none for another one.
func observerOwners(dir string, projects []string) []string {
	parts := strings.Split(dir, "/")
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] == "artifacts" && parts[i+1] == "bin" {
			return slices.DeleteFunc(slices.Clone(projects), func(p string) bool {
				return !strings.EqualFold(observerProject(p), parts[i+2])
			})
		}
	}
	for d := dir; ; d = path.Dir(d) {
		var owners []string
		for _, p := range projects {
			if path.Dir(p) == d {
				owners = append(owners, p)
			}
		}
		if len(owners) > 0 || d == "." {
			return owners
		}
	}
}

// observerCsproj says whether p is a C# project file: the extension counts in any case.
func observerCsproj(p string) bool { return strings.EqualFold(path.Ext(p), ".csproj") }

// observerProject is the assembly name of the project file p.
func observerProject(p string) string { return strings.TrimSuffix(path.Base(p), path.Ext(p)) }

// observerMatches gives the .csproj files an assembly name stands for and how many of them are test projects. A file
// bears the name only by both comparisons: equal lower-case names and strings.EqualFold.
func observerMatches(named map[string][]string, assembly string) (matching []string, tests int) {
	for _, q := range named[strings.ToLower(assembly)] {
		if strings.EqualFold(observerProject(q), assembly) {
			matching = append(matching, q)
			if csharpTestProject(q) {
				tests++
			}
		}
	}
	return matching, tests
}

// observerOneProject gives the project an assembly name stands for: only when one .csproj at all has its lower-case
// name, and observerMatches counts it as a test project. Both TRX entry points match by it.
func observerOneProject(named map[string][]string, assembly string) (string, bool) {
	name := strings.ToLower(assembly)
	if _, tests := observerMatches(named, assembly); len(named[name]) != 1 || tests != 1 {
		return "", false
	}
	return named[name][0], true
}

// observerUsual says whether the dll f lies in the ordinary output place of project: bin/ under its folder, or its
// folder of the artifacts layout.
func observerUsual(f, project string, all []string) bool {
	return strings.HasPrefix(f, path.Join(path.Dir(project), "bin")+"/") ||
		strings.Contains("/"+f, "/artifacts/bin/") && slices.Contains(observerOwners(path.Dir(f), all), project)
}

// observerNamed gives the tree's .csproj files, all of them and by lower-cased assembly name, and how many test projects
// have each name.
func observerNamed(tree []string) (all []string, named map[string][]string, tests map[string]int) {
	named, tests = map[string][]string{}, map[string]int{}
	for _, p := range tree {
		if observerCsproj(p) {
			name := strings.ToLower(observerProject(p))
			all, named[name] = append(all, p), append(named[name], p)
			if csharpTestProject(p) {
				tests[name]++
			}
		}
	}
	return all, named, tests
}
