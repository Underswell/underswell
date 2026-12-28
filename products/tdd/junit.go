package tdd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// JUnit XML (Java's Surefire reports, pytest's --junitxml): each <testcase> of a report as one JUnitCase, keeping only
// deterministic text (the result's type and message, trimmed; no times, no stack trace; colour codes, which XML 1.0
// cannot hold and pytest writes as "#x1B[...m" and Surefire as "&#27;[...m", dropped). A report that does not parse, a
// case with more than one result, or an element this decoder does not know (Surefire's rerun and flaky elements among
// them) or text where none belongs is an error, so its file fails as a package (never Red). Only properties, system-out
// and system-err are skipped, in a suite or a case.

// JUnitCase is one test case of a report: its class, its name, passed, failed, errored or skipped, for a failure or an
// error "<type>: <message>" (either part alone when the other is empty), and its file attribute (pytest's xunit1 family
// writes the test file's path; Surefire writes none).
type JUnitCase struct {
	ClassName, Name, Status, Message string
	File                             string
}

var (
	junitANSI    = regexp.MustCompile("(#x1B|&#27;)[[][0-9;]*[A-Za-z]")
	junitResults = map[string]string{"failure": "failed", "error": "errored", "skipped": "skipped"}
	junitIgnored = map[string]bool{"properties": true, "system-out": true, "system-err": true}
)

func junitAttr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// junitMessage is "<type>: <message>", either alone when the other is empty, each without colour codes and trimmed.
func junitMessage(e xml.StartElement) string {
	var parts []string
	for _, name := range []string{"type", "message"} {
		if v := strings.TrimSpace(junitANSI.ReplaceAllString(junitAttr(e, name), "")); v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, ": ")
}

// junitPlace is what an element does inside parent ("" at the root): "root", "suite", "case", "result", "skip", or ""
// when it is refused.
func junitPlace(parent, name string, seenRoot bool) string {
	switch {
	case parent == "" && !seenRoot && (name == "testsuite" || name == "testsuites"):
		return "root"
	case (parent == "testcase" || parent == "testsuite") && junitIgnored[name]:
		return "skip"
	case parent == "testcase" && junitResults[name] != "":
		return "result"
	case parent == "testsuite" && name == "testcase":
		return "case"
	case name == "testsuite" && (parent == "testsuites" || parent == "testsuite"):
		return "suite"
	}
	return ""
}

// DecodeJUnit reads one report: a <testsuite>, or <testsuites> holding them, and nothing after it (a leading byte order
// mark allowed).
func DecodeJUnit(raw []byte) ([]JUnitCase, error) {
	return readJUnit(raw, nil)
}

// readJUnit is DecodeJUnit that also appends to types, when not nil, each case's result type attribute as written.
func readJUnit(raw []byte, types *[]string) ([]JUnitCase, error) {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte(string(rune(0xfeff))))))
	var out []JUnitCase
	var stack []string
	var c JUnitCase
	kind := ""
	results, seenRoot := 0, false
	for {
		tok, err := d.Token()
		if err == io.EOF && seenRoot && len(stack) == 0 {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("the JUnit report does not parse: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name, parent := t.Name.Local, ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			switch junitPlace(parent, name, seenRoot) {
			case "":
				if parent == "" {
					return nil, fmt.Errorf("the JUnit report's root is not one <testsuite> or <testsuites> (found <%s>)", name)
				}
				return nil, fmt.Errorf("the JUnit report has <%s> inside <%s>", name, parent)
			case "skip":
				if err := d.Skip(); err != nil {
					return nil, fmt.Errorf("the JUnit report does not parse: %v", err)
				}
				continue
			case "result":
				if results++; results > 1 {
					return nil, fmt.Errorf("case %s.%s has more than one result", c.ClassName, c.Name)
				}
				c.Status = junitResults[name]
				if name != "skipped" {
					c.Message, kind = junitMessage(t), junitAttr(t, "type")
				}
			case "case":
				c, results = JUnitCase{ClassName: junitAttr(t, "classname"), Name: junitAttr(t, "name"), Status: "passed", File: junitAttr(t, "file")}, 0
				kind = ""
				if c.Name == "" {
					return nil, fmt.Errorf("a case of class %q has no name", c.ClassName)
				}
			}
			seenRoot = true
			stack = append(stack, name)
		case xml.EndElement:
			if stack = stack[:len(stack)-1]; t.Name.Local == "testcase" {
				out = append(out, c)
				if types != nil {
					*types = append(*types, kind)
				}
			}
		case xml.CharData:
			switch n := len(stack); {
			case len(bytes.TrimSpace(t)) == 0:
			case n == 0:
				return nil, fmt.Errorf("the JUnit report has text outside its root")
			case junitResults[stack[n-1]] == "":
				return nil, fmt.Errorf("the JUnit report has text inside <%s>", stack[n-1])
			}
		}
	}
}
