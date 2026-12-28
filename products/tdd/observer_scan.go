package tdd

import (
	"path"
	"slices"
	"sort"
	"strings"
)

// gradleBuildFiles are the files that make a folder a Gradle build or module.
var gradleBuildFiles = []string{"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"}

// gradleReports reports whether the run reads the reports a Gradle build writes, under build/.
func gradleReports(a ObserverArgs) bool { return strings.HasPrefix(a.ReportsGlob, "build/") }

// observerScan gives the reasons the tree must not run, before any step (G2; design section 2 item 3): a file that
// looks like the run's own report (Surefire: a file the reports pattern matches; the other report formats: a file with
// the report's base name), and an output directory beside a build file: target/ beside a pom.xml, for a Gradle run
// build/ beside a Gradle build file, bin/ or obj/ beside a *.csproj, and for Vitest node_modules/ at any depth. A
// directory of that name elsewhere is not refused. files are the tree's file paths, relative and "/"-separated.
func observerScan(a ObserverArgs, files []string) []string {
	present := map[string]bool{}
	for _, f := range files {
		present[f] = true
	}
	csproj := map[string]bool{}
	for _, f := range files {
		if observerCsproj(f) {
			csproj[path.Dir(f)] = true
		}
	}
	globDir, globBase := path.Split(a.ReportsGlob)
	_, reportBase := path.Split(a.Report)
	reasons := map[string]bool{}
	for _, f := range files {
		dir, base := path.Split(f)
		if a.ReportsGlob != "" && (dir == globDir || strings.HasSuffix(dir, "/"+globDir)) {
			if ok, _ := path.Match(globBase, base); ok {
				reasons["the tree holds a report file "+f] = true
			}
		}
		if a.Format == "trx" && a.ReportsGlob != "" {
			if ok, _ := path.Match(globBase, base); ok {
				reasons["the tree holds a report file "+f] = true
			}
		}
		if reportBase != "" && base == reportBase {
			reasons["the tree holds a report file "+f] = true
		}
		parts := strings.Split(f, "/")
		for i := 0; i < len(parts); i++ {
			parent := strings.Join(parts[:i], "/")
			if parent == "" {
				parent = "."
			}
			pom := path.Join(parent, "pom.xml")
			switch {
			case parts[i] == "build" && gradleReports(a) && slices.ContainsFunc(gradleBuildFiles, func(n string) bool { return present[path.Join(parent, n)] }):
				reasons["the tree holds an output directory "+path.Join(parent, "build")+"/ beside a Gradle build file"] = true
			case parts[i] == "target" && present[pom]:
				reasons["the tree holds an output directory "+path.Join(parent, "target")+"/ beside "+pom] = true
			case (parts[i] == "bin" || parts[i] == "obj") && csproj[parent]:
				reasons["the tree holds an output directory "+path.Join(parent, parts[i])+"/ beside a .csproj"] = true
			case parts[i] == "node_modules" && a.Format == "vitest":
				reasons["the tree holds a node_modules directory "+path.Join(parent, "node_modules")+"/"] = true
			}
		}
	}
	out := make([]string, 0, len(reasons))
	for r := range reasons {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}
