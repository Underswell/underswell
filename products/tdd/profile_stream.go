package tdd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// G1: each new profile's decoder fills vitest.go's neutral model and ProfileStream writes the go test -json stream, the
// registered Angular command's too; VitestStream is the writer of the legacy uw-vitest-observer alone. The differences:
// a case needs minDepth titles; an "errored" case, a file path that is not relative or holds whitespace, a file
// reported twice, a name that is also a group of other cases, or a full name over MaxNameBytes fails its file as a
// package with no test, so it is never a Red. A file with no case passes; the whole-run zero rule is the driver's.

// profileNL is the line feed.
const profileNL = string(rune(10))

// profileTest is a case's test name: "Test", then its titles escaped and joined by "/", with at least minDepth titles.
func profileTest(titles []string, minDepth int) (string, error) {
	if len(titles) < minDepth || len(titles) == 0 {
		return "", fmt.Errorf("a case with %d title(s) has no test name (this profile needs %d)", len(titles), minDepth)
	}
	parts := make([]string, len(titles))
	for i, t := range titles {
		if t == "" {
			return "", fmt.Errorf("a case with an empty title has no test name")
		}
		parts[i] = vitestEscape(t)
	}
	return "Test" + strings.Join(parts, "/"), nil
}

// caseName is c's test name. A Vitest case outside every describe is "Test-" and its title: no other name has a "-",
// which the escape writes as %2D.
func caseName(c VitestCase, minDepth int) (string, error) {
	if c.outsideDescribe && c.Titles[0] != "" {
		return "Test-" + vitestEscape(c.Titles[0]), nil
	}
	return profileTest(c.Titles, minDepth)
}

// profileReasons are the reasons file fails as a package, sorted; none for a file whose cases all have a name.
func profileReasons(file VitestFile, minDepth int) []string {
	if file.Error != "" {
		return []string{file.Error}
	}
	var reasons []string
	if strings.IndexFunc(file.Path, unicode.IsSpace) >= 0 {
		reasons = append(reasons, fmt.Sprintf("the file path %q holds whitespace", file.Path))
	}
	for _, part := range strings.Split(file.Path, "/") {
		if part == "" || part == "." || part == ".." {
			reasons = append(reasons, fmt.Sprintf("the file path %q is not a relative file path", file.Path))
			break
		}
	}
	seen := map[string]bool{}
	for _, c := range file.Cases {
		name, err := caseName(c, minDepth)
		if err != nil {
			reasons = append(reasons, err.Error())
			continue
		}
		if n := len(file.Path) + 1 + len(name); n > MaxNameBytes {
			reasons = append(reasons, fmt.Sprintf("a test name of %d bytes with its package is longer than %d", n, MaxNameBytes))
		}
		seen[name] = true
		switch c.Status {
		case "passed", "failed", "skipped":
		case "errored":
			first := ""
			if len(c.Failures) != 0 {
				first, _, _ = strings.Cut(c.Failures[0], profileNL)
			}
			reasons = append(reasons, fmt.Sprintf("errored case %s: %s", name, first))
		default:
			reasons = append(reasons, fmt.Sprintf("unknown status %q for %s", c.Status, name))
		}
	}
	for name := range seen {
		for i := strings.LastIndex(name, "/"); i > 0; i = strings.LastIndex(name[:i], "/") {
			if seen[name[:i]] {
				reasons = append(reasons, "test "+name[:i]+" is both a case and a group")
			}
		}
	}
	sort.Strings(reasons)
	return slices.Compact(reasons)
}

// profileEmit writes one file's events with encoder and reports whether the file failed.
func profileEmit(encoder *json.Encoder, file VitestFile, minDepth int) (failed bool) {
	emit := func(action, test, output, outputType string) {
		_ = encoder.Encode(event{Action: action, Package: file.Path, Test: test, Output: output, OutputType: outputType})
	}
	fail := func() bool {
		emit("output", "", "FAIL"+profileNL, "frame")
		emit("fail", "", "", "")
		return true
	}
	if reasons := profileReasons(file, minDepth); len(reasons) != 0 {
		for _, reason := range reasons {
			line := strings.TrimRight(reason, profileNL) + profileNL
			emit("output", "", line, "")
			// only a reason this code made of a case is marked: a file's own error text may hold the same words
			if file.Error == "" && strings.HasPrefix(reason, erroredPrefix) {
				emit(erroredAction, "", line, "")
			}
		}
		return fail()
	}
	type node struct {
		children map[string]*node
		cases    []*VitestCase
	}
	root := &node{children: map[string]*node{}}
	for i := range file.Cases {
		name, _ := caseName(file.Cases[i], minDepth)
		parent := root
		for _, part := range strings.Split(name, "/") {
			if parent.children[part] == nil {
				parent.children[part] = &node{children: map[string]*node{}}
			}
			parent = parent.children[part]
		}
		parent.cases = append(parent.cases, &file.Cases[i])
	}
	var visit func(*node, string) string
	visit = func(n *node, name string) string {
		if name != "" {
			emit("run", name, "", "")
		}
		status := "skip"
		c := joinCases(n.cases)
		if c != nil && c.Status == "passed" {
			status = "pass"
		} else if c != nil && c.Status == "failed" {
			status = "fail"
			for _, message := range c.Failures {
				emit("output", name, strings.TrimRight(message, profileNL)+profileNL, "error")
			}
			if c.AlsoSkipped {
				emit("skip", name, "", "")
			}
		}
		names := make([]string, 0, len(n.children))
		for part := range n.children {
			names = append(names, part)
		}
		sort.Strings(names)
		for _, part := range names {
			child := part
			if name != "" {
				child = name + "/" + part
			}
			if s := visit(n.children[part], child); s == "fail" || s == "pass" && status == "skip" {
				status = s
			}
		}
		if name != "" {
			mark := ""
			if c == nil && status == "skip" {
				mark = groupEvent
			}
			emit(status, name, "", mark)
		}
		return status
	}
	if visit(root, "") == "fail" {
		return fail()
	}
	emit("pass", "", "", "")
	return false
}

// ProfileStream writes files as a go test -json stream, in path order; failed is true when any file fails or there is
// no file. A path given twice is one file error.
func ProfileStream(files []VitestFile, minDepth int) (stream []byte, failed bool) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	files = uncheckedEmit(encoder, files) // first, so that a cut stream keeps it
	if len(files) == 0 {
		return nil, true
	}
	merged := slices.Clone(files)
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].Path < merged[j].Path })
	files = nil
	for _, f := range merged {
		if n := len(files); n > 0 && files[n-1].Path == f.Path {
			files[n-1] = VitestFile{Path: f.Path, Error: "the file " + f.Path + " is reported more than once"}
			continue
		}
		files = append(files, f)
	}
	for _, file := range files {
		if profileEmit(encoder, file, minDepth) {
			failed = true
		}
	}
	return out.Bytes(), failed
}
