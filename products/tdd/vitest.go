package tdd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// The Angular profile's trusted driver: one Vitest run as the go test -json stream that parse,
// untested and Witness read. Reading Vitest's JSON report into this model is a later task, checked
// against M0's real report.

// VitestCase is one case: its describe titles, then its own; "passed", "failed" or "skipped";
// and a failed case's messages.
type VitestCase struct {
	Titles   []string
	Status   string
	Failures []string
	// failureType is the type attribute of a JUnit report's result, as written; only a Gradle run reads it.
	failureType string
	// AlsoSkipped: the case failed, and another of its name or another TRX report of it did not run; the stream says both.
	AlsoSkipped bool
	// outsideDescribe: a Vitest case with its own title only, set by the driver; no other decoder sets it.
	outsideDescribe bool
}

// outsideEveryDescribe marks the cases that stand outside every describe.
func outsideEveryDescribe(files []VitestFile) []VitestFile {
	for _, f := range files {
		for i := range f.Cases {
			f.Cases[i].outsideDescribe = len(f.Cases[i].Titles) == 1
		}
	}
	return files
}

// VitestFile is one spec file: its path from the repository root, the error that kept it from
// running (a crash, a spec that does not compile), and its cases.
type VitestFile struct {
	Path      string
	Unchecked string // A check that was not run; such a file is no package and is written as its own event
	Error     string
	Cases     []VitestCase
}

// vitestTest is a case's test name: "Test", then its titles escaped and joined by "/". A case with
// no describe or an empty title has none: the driver fails its file.
func vitestTest(titles []string) (string, error) {
	if len(titles) < 2 {
		return "", errors.New("a case with no describe has no test name")
	}
	parts := make([]string, len(titles))
	for i, t := range titles {
		if t == "" {
			return "", errors.New("a case with an empty title has no test name")
		}
		parts[i] = vitestEscape(t)
	}
	return "Test" + strings.Join(parts, "/"), nil
}

// vitestEscape writes each byte outside A-Z, a-z, 0-9 and "_" as "%" and two hex digits.
func vitestEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || '0' <= c && c <= '9' || 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// VitestStream writes the stream the judges read. (checked) Output lines end with one newline; a failed file needs a
// failed case. (checked)
func VitestStream(files []VitestFile) (stream []byte, failed bool) {
	if len(files) == 0 {
		return nil, true
	}
	files = append([]VitestFile(nil), files...)
	sort.Slice(files, func(i, j int) bool {
		if files[i].Path != files[j].Path {
			return files[i].Path < files[j].Path
		}
		a, _ := json.Marshal(files[i])
		b, _ := json.Marshal(files[j])
		return bytes.Compare(a, b) < 0
	})
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	type node struct {
		children map[string]*node
		cases    []*VitestCase
	}
	for _, file := range files {
		emit := func(action, test, output, outputType string) {
			_ = encoder.Encode(event{Action: action, Package: file.Path, Test: test, Output: output, OutputType: outputType})
		}
		failPackage := func() {
			emit("output", "", "FAIL\n", "frame")
			emit("fail", "", "", "")
			failed = true
		}
		root := &node{children: map[string]*node{}}
		var reasons []string
		for i := range file.Cases {
			c := &file.Cases[i]
			name, err := vitestTest(c.Titles)
			if err != nil {
				reasons = append(reasons, err.Error())
				continue
			}
			switch c.Status {
			case "passed", "failed", "skipped":
			default:
				reasons = append(reasons, fmt.Sprintf("unknown status %q for %s", c.Status, name))
			}
			parent := root
			for _, part := range strings.Split(name, "/") {
				if parent.children[part] == nil {
					parent.children[part] = &node{children: map[string]*node{}}
				}
				parent = parent.children[part]
			}
			parent.cases = append(parent.cases, c)
		}
		if file.Error != "" {
			reasons = []string{file.Error}
		}
		if len(reasons) != 0 {
			sort.Strings(reasons)
			for _, reason := range reasons {
				emit("output", "", strings.TrimRight(reason, "\n")+"\n", "")
			}
			failPackage()
			continue
		}
		var visit func(*node, string) string
		visit = func(n *node, name string) string {
			if name != "" {
				emit("run", name, "", "")
			}
			status := "skip"
			c := joinCases(n.cases)
			if c != nil {
				switch c.Status {
				case "passed":
					status = "pass"
				case "failed":
					status = "fail"
					for _, message := range c.Failures {
						emit("output", name, strings.TrimRight(message, "\n")+"\n", "error")
					}
					if c.AlsoSkipped {
						emit("skip", name, "", "")
					}
				}
			}
			names := make([]string, 0, len(n.children))
			for part := range n.children {
				names = append(names, part)
			}
			sort.Strings(names)
			for _, part := range names {
				childName := part
				if name != "" {
					childName = name + "/" + part
				}
				childStatus := visit(n.children[part], childName)
				if childStatus == "fail" || childStatus == "pass" && status == "skip" {
					status = childStatus
				}
			}
			if name != "" {
				mark, own := "", status
				if c == nil && status == "skip" {
					mark = groupEvent
				}
				// a passing child never hides the skipped case of its parent
				if c != nil && c.Status == "skipped" && status == "pass" {
					own = "skip"
				}
				emit(own, name, "", mark)
			}
			return status
		}
		if visit(root, "") == "fail" {
			failPackage()
		} else {
			emit("pass", "", "", "")
		}
	}
	return out.Bytes(), failed
}
