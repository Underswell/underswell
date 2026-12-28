// Package prep holds the pure parts of the dependency preparation of the dynamic sandbox (design dyn-sandbox section
// 4 as amended by its rev2): which files of the start tree a preparation reads, its key, and the digests of the
// cache it writes. No I/O, no process, no network.
package prep

import (
	"path"
	"slices"
	"strings"

	"underswell/internal/toolchain"
)

// inputNames are, per build tool, the file names a preparation reads wherever they lie; inputDirs, the directories
// read whole. Python reads its files at the root only.
var (
	inputNames = map[string][]string{
		"maven": {"pom.xml"},
		"gradle": {"settings.gradle", "settings.gradle.kts", "build.gradle", "build.gradle.kts", "gradle.properties", "gradle-wrapper.properties",
			"gradle.lockfile", "buildscript-gradle.lockfile", "settings-gradle.lockfile"},
		"dotnet": {"global.json", "nuget.config", "NuGet.config", "NuGet.Config", "packages.lock.json"},
		"python": {"pyproject.toml", "setup.cfg", "uv.lock", "poetry.lock", "pdm.lock", "Pipfile", "Pipfile.lock"},
	}
	inputDirs = map[string][]string{"maven": {".mvn/"}, "gradle": {"buildSrc/", "build-logic/"}}
	// gradleExts end the applied build scripts and version catalogs a Gradle preparation reads wherever they lie: those the
	// control tables of the Gradle forms protect.
	gradleExts = []string{".gradle", ".gradle.kts", ".versions.toml"}
	dotnetExts = []string{".sln", ".slnx", ".slnf", ".csproj", ".fsproj", ".vbproj", ".props", ".targets"}
)

// Inputs are the files of paths (the start tree, slash separated) that a preparation with build tool reads: the
// build files and nothing else, so no source file reaches the networked step (design 4.1). Python's lock kinds share
// one set; setup.py is never an input (it is code). An unknown tool reads nothing.
func Inputs(tool string, paths []string) []string {
	set := map[string]string{"maven": "maven", "gradle": "gradle", "dotnet": "dotnet", "uv": "python", "poetry": "python",
		"pdm": "python", "pipenv": "python", "requirements": "python", "unlocked": "python"}[tool]
	var out []string
	for _, p := range paths {
		name, dir := path.Base(p), path.Dir(p)
		take := slices.Contains(inputNames[set], name) && (set != "python" || dir == ".")
		take = take || slices.ContainsFunc(inputDirs[set], func(d string) bool { return strings.HasPrefix(p, d) })
		take = take || set == "gradle" && slices.ContainsFunc(gradleExts, func(e string) bool { return strings.HasSuffix(name, e) })
		take = take || set == "dotnet" && (slices.Contains(dotnetExts, path.Ext(name)) || strings.HasSuffix(name, ".lock.json"))
		take = take || set == "python" && dir == "." && strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt")
		take = take || set == "maven" && toolchain.MavenMarker(p, func(q string) bool { return slices.Contains(paths, q) }) == p
		if take && !strings.HasPrefix(p, ".git/") {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
