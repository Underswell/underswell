package tdd

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// jvmFiles maps the reports of a run, each in the folder dir of its module, to the neutral model, one file for each test
// file; typed also keeps each failed case's failure type, which a Gradle run judges by.
func jvmFiles(reports map[string][]byte, dir string, typed bool, places jvmPlaces) ([]VitestFile, error) {
	names := make([]string, 0, len(reports))
	for name := range reports {
		names = append(names, name)
	}
	slices.Sort(names)
	seen := map[string]bool{}
	for _, name := range names {
		module := jvmReportModule(name, dir)
		class := strings.TrimSuffix(strings.TrimPrefix(path.Base(name), "TEST-"), ".xml")
		var types []string
		if jvmNested(module) {
			places.file(module + places.root + path.Base(name)).fail(name + ": its module folder " + module + " lies under a test root")
			continue
		}
		cases, err := readJUnit(reports[name], &types)
		if seen[module+class] && err == nil {
			err = fmt.Errorf("a second report of class %s", class)
		}
		seen[module+class] = true
		if err != nil {
			f, _, perr := places.place(module, class)
			if perr != nil {
				return nil, perr
			}
			if f == nil {
				f = places.file(module + places.root + path.Base(name))
			}
			f.fail(name + ": " + err.Error())
			continue
		}
		for i, c := range cases {
			f, problem, err := places.place(module, c.ClassName)
			if err != nil {
				return nil, err
			}
			if f == nil {
				f = places.file(module + places.root + path.Base(name))
			}
			if problem != "" {
				f.fail(problem)
				continue
			}
			titles := append(strings.Split(c.ClassName, "$")[1:], strings.TrimSuffix(c.Name, "()"))
			vc := VitestCase{Titles: titles, Status: c.Status}
			if c.Status == "failed" || c.Status == "errored" {
				vc.Failures = []string{c.Message}
				if typed {
					vc.failureType = types[i]
				}
			}
			f.Cases = append(f.Cases, vc)
		}
	}
	out := make([]VitestFile, 0, len(places.files))
	for _, f := range places.files {
		out = append(out, *f)
	}
	slices.SortFunc(out, func(a, b VitestFile) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}
