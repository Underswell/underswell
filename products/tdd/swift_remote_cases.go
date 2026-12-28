package tdd

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// swiftNL is the line feed.
const swiftNL = string(rune(10))

// swiftWhere gives a function test's file ID and titles from its test ID, "Module.Name/Inner/File.swift:line:column": the file ID is the
// module and the file's base name (what #fileID says), the titles are the names after the module, without the source location.
func swiftWhere(t SwiftTest) (fileID string, titles []string, err error) {
	parts := strings.Split(t.ID, "/")
	module, first, _ := strings.Cut(parts[0], ".")
	if n := len(parts); n < 2 || strings.Count(parts[n-1], ":") != 2 || module == "" || first == "" {
		return "", nil, fmt.Errorf("test id %q is not Module.Name/File.swift:line:column", t.ID)
	}
	return module + "/" + path.Base(t.File), append([]string{first}, parts[1:len(parts)-1]...), nil
}

// swiftFiles turns the function tests of a bound stream into the neutral model of a profile: one file per file ID and one case per test,
// passed, skipped, failed (an expectation failed) or errored (a thrown error, which a profile never takes for a Red). A failed case holds the
// message of each issue that is not known, with each test file's absolute path written as its file ID and the workspace root dropped, so two
// runs in two workspaces give the same witness.
func swiftFiles(run SwiftRun, root string) ([]VitestFile, error) {
	var tests []SwiftTest // the function tests, longest file path first, so a path that holds another is replaced whole
	for _, t := range run.Tests {
		if t.Kind == "function" {
			tests = append(tests, t)
		}
	}
	slices.SortStableFunc(tests, func(a, b SwiftTest) int { return len(b.File) - len(a.File) })
	var pairs []string
	for _, t := range tests {
		id, _, err := swiftWhere(t)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, t.File, id)
	}
	norm := strings.NewReplacer(append(pairs, root+"/", "")...)
	messages := map[string][]string{}
	for _, e := range run.Events {
		if e.Kind == "issueRecorded" && !e.Known {
			messages[e.TestID] = append(messages[e.TestID], norm.Replace(strings.Join(e.Texts, swiftNL)))
		}
	}
	status := map[string]string{"passed": "passed", "skipped": "skipped", "failed": "failed", "error": "errored"}
	outcomes, byPath := SwiftOutcomes(run), map[string]*VitestFile{}
	for _, t := range run.Tests {
		if t.Kind != "function" {
			continue
		}
		id, titles, _ := swiftWhere(t) // read above
		if byPath[id] == nil {
			byPath[id] = &VitestFile{Path: id}
		}
		c := VitestCase{Titles: titles, Status: status[outcomes[t.ID]]}
		if c.Status == "failed" || c.Status == "errored" {
			c.Failures = messages[t.ID]
		}
		byPath[id].Cases = append(byPath[id].Cases, c)
	}
	var files []VitestFile // ProfileStream puts them in path order
	for _, f := range byPath {
		files = append(files, *f)
	}
	return files, nil
}
