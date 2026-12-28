package toolchain

import (
	"errors"
	"path"
	"slices"
)

// rootFiles are, per ecosystem, the root files that name a build tool, in precedence order.
var rootFiles = map[string][][2]string{
	"jvm":    {{"pom.xml", "maven"}, {"settings.gradle.kts", "gradle"}, {"settings.gradle", "gradle"}, {"build.gradle.kts", "gradle"}, {"build.gradle", "gradle"}},
	"python": {{"uv.lock", "uv"}, {"poetry.lock", "poetry"}, {"pdm.lock", "pdm"}, {"Pipfile.lock", "pipenv"}, {"requirements.txt", "requirements"}, {"pyproject.toml", "unlocked"}},
}

// locks are the Python lock kinds: a tree may hold one.
var locks = []string{"uv", "poetry", "pdm", "pipenv"}

// DetectBuild gives ecosystem's build tool from the start tree's paths (slash separated, relative to the root). Only
// root files count. Maven and Gradle both, two Python lock files, or several .NET roots are refused by name; line 1
// names the file as a whole, line 0 a file that is absent.
func DetectBuild(ecosystem string, paths []string) (Build, error) {
	if ecosystem == "dotnet" {
		return detectDotnet(paths)
	}
	fs := rootFiles[ecosystem]
	if fs == nil {
		return Build{}, errors.New("toolchain: no build tool is known for the ecosystem " + ecosystem)
	}
	var found []Build
	for _, f := range fs {
		if slices.Contains(paths, f[0]) {
			found = append(found, Build{ecosystem, f[1], f[0]})
		}
	}
	if len(found) == 0 {
		return Build{}, &Refusal{"a " + ecosystem + " build file", fs[0][0], 0, "no file of the " + ecosystem + " build tools is in the root"}
	}
	for _, b := range found[1:] {
		if b.Tool != found[0].Tool && (ecosystem == "jvm" || slices.Contains(locks, b.Tool)) {
			return Build{}, &Refusal{"two build tools, " + found[0].Tool + " (" + found[0].File + ") and " + b.Tool, b.File, 1, "a project builds with one; remove the other's files"}
		}
	}
	return found[0], nil
}

// Reads reports whether a reader takes the file: the start tree's files a resolution reads.
func Reads(file string) bool {
	return slices.ContainsFunc(readers, func(r reader) bool { return r.match(path.Base(file)) })
}
