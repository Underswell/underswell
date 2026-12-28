package toolchain

import (
	"path"
	"slices"
	"strings"
)

// Build is the build tool of one ecosystem, detected from the paths of the start tree (the profile fixes the
// language and its runner; the build tool and the package manager follow the project).
type Build struct {
	Ecosystem string // jvm, dotnet or python
	Tool      string // maven, gradle, dotnet; for python the lock kind: uv, poetry, pdm, pipenv, requirements or unlocked
	File      string // the root file that names it
}

// isDotnetRoot takes what dotnet build finds in the root: a solution or a project file.
func isDotnetRoot(name string) bool {
	return strings.HasSuffix(name, ".sln") || strings.HasSuffix(name, ".slnx") || isMSBuild(name) && name != "Directory.Build.props"
}

// detectDotnet gives the one solution or project file in the root; none, or several, is refused (dotnet build in the
// root takes exactly one).
func detectDotnet(paths []string) (Build, error) {
	var found []string
	for _, p := range paths {
		if path.Dir(p) == "." && isDotnetRoot(p) {
			found = append(found, p)
		}
	}
	slices.Sort(found)
	switch {
	case len(found) == 0:
		return Build{}, &Refusal{"a .NET solution or project", "*.sln", 0, "dotnet build in the root finds none"}
	case len(found) > 1:
		return Build{}, &Refusal{"the .NET roots " + found[0] + " and " + found[1], found[1], 1, "dotnet build in the root needs exactly one"}
	}
	return Build{"dotnet", "dotnet", found[0]}, nil
}
