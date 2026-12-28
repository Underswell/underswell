package tdd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// trxPlain refuses a prefixed element or attribute and any xmlns:* declaration, anywhere in the report: the readers take
// names without prefixes, and VSTest's logger writes none. It reads the whole report before any reader does.
func trxPlain(raw []byte) error {
	d := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := d.RawToken()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("the TRX report does not parse: %v", err)
		}
		t, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if t.Name.Space != "" {
			return fmt.Errorf("the report has <%s:%s> with a prefix", t.Name.Space, t.Name.Local)
		}
		for _, a := range t.Attr {
			if a.Name.Space != "" {
				return fmt.Errorf("the report has the prefixed attribute %s:%s", a.Name.Space, a.Name.Local)
			}
		}
	}
}

var trxOnce = map[string]bool{"TestRun/Results": true, "TestRun/TestDefinitions": true, "TestRun/ResultSummary": true,
	"TestRun/ResultSummary/Counters": true}

// trxStrict refuses a report that trxPlain and trxRead accepted when a field that counts can be read in two ways: an
// element of another namespace, an attribute name twice, a second container, a second method of one definition.
func trxStrict(raw []byte) error {
	d := xml.NewDecoder(bytes.NewReader(raw))
	var stack []string
	space, seen, methods := "", map[string]bool{}, 0
	for tok, err := d.Token(); err == nil; tok, err = d.Token() {
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) == 0 {
				space = t.Name.Space
			}
			stack = append(stack, t.Name.Local)
			where := strings.Join(stack, "/")
			if t.Name.Space != space {
				return fmt.Errorf("the report has <%s> in another namespace", t.Name.Local)
			}
			if trxOnce[where] && seen[where] {
				return fmt.Errorf("the report has a second %s element", t.Name.Local)
			}
			seen[where] = true
			switch where {
			case "TestRun/TestDefinitions/UnitTest":
				methods = 0
			case "TestRun/TestDefinitions/UnitTest/TestMethod":
				if methods++; methods > 1 {
					return fmt.Errorf("the report has a second method for one test")
				}
			}
			names := map[string]bool{}
			for _, a := range t.Attr {
				if names[a.Name.Local] {
					return fmt.Errorf("the report gives %s of <%s> twice", a.Name.Local, t.Name.Local)
				}
				names[a.Name.Local] = true
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	return nil
}
