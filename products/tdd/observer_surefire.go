package tdd

import (
	"fmt"
	"path"
	"strings"
)

// observerSurefire reads the Surefire reports under r.Root, gives each class the test file of the pre-run listing that
// holds it (jvmFinder) and fails
// the run when a class was compiled into a runner root's package (surefireShadows).
func observerSurefire(a ObserverArgs, sys ObserverSystem, r observerReport) ([]VitestFile, error) {
	testRoot, ext, _ := jvmLayout(a.Format)
	tree, err := sys.Files(r.Root)
	if err != nil {
		return nil, err
	}
	globDir, globBase := path.Split(a.ReportsGlob)
	reports := map[string][]byte{}
	for _, f := range tree {
		dir, base := path.Split(f)
		if ok, _ := path.Match(globBase, base); ok && (dir == globDir || strings.HasSuffix(dir, "/"+globDir)) {
			raw, err := sys.ReadFile(path.Join(r.Root, f))
			if err != nil {
				return nil, err
			}
			reports[f] = raw
		}
	}
	if len(reports) == 0 {
		return nil, fmt.Errorf("no report matches %s", a.ReportsGlob)
	}
	places := jvmPlaces{files: map[string]*VitestFile{}, root: testRoot, ext: ext, locate: jvmFinder(r.Tree, r.Sources, testRoot, ext)}
	files, err := jvmFiles(reports, globDir, gradleReports(a), places)
	if err != nil {
		return nil, err
	}
	if gradleReports(a) {
		gradleStatuses(files)
	}
	shadows := surefireShadows
	if gradleReports(a) {
		shadows = gradleShadows
	}
	if s := shadows(a.Format, tree); len(s) != 0 {
		files = append([]VitestFile{{Path: observerPackage, Error: "classes compiled into a runner root's package (R3-8): " + strings.Join(s, ", ")}}, files...)
	}
	return files, nil
}
