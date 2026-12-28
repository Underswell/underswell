package tdd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
)

// SwiftXUnit is the xunit.xml of a Swift test run: its cases as classname.name, and which of them hold a failure element.
type SwiftXUnit struct {
	Cases  []string
	Failed map[string]bool
}

func xunitAttr(se xml.StartElement, name string) string {
	for _, a := range se.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// ParseSwiftXUnit reads the element tokens. The tests, failures and skipped counts of the testsuites must equal the cases, failure
// elements and skipped elements found, the errors count must be 0, and a case named twice is refused.
func ParseSwiftXUnit(raw []byte) (SwiftXUnit, error) {
	x := SwiftXUnit{Failed: map[string]bool{}}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var left [3]int // declared minus found: tests, failures, skipped
	seen, cur := map[string]bool{}, ""
	for tok, err := dec.Token(); err != io.EOF; tok, err = dec.Token() {
		if err != nil {
			return SwiftXUnit{}, err
		}
		se, _ := tok.(xml.StartElement)
		switch {
		case se.Name.Local == "testsuite":
			for i, name := range []string{"tests", "failures", "skipped", "errors"} {
				n, err := strconv.Atoi(xunitAttr(se, name))
				if err != nil || (i == 3 && n != 0) {
					return SwiftXUnit{}, fmt.Errorf("testsuite %s is %q", name, xunitAttr(se, name))
				}
				if i < 3 {
					left[i] += n
				}
			}
		case se.Name.Local == "testcase":
			cur = xunitAttr(se, "classname") + "." + xunitAttr(se, "name")
			if xunitAttr(se, "classname") == "" || xunitAttr(se, "name") == "" || seen[cur] {
				return SwiftXUnit{}, fmt.Errorf("the case %q has no name or is named twice", cur)
			}
			seen[cur] = true
			x.Cases = append(x.Cases, cur)
			left[0]--
		case se.Name.Local == "failure" && cur != "":
			x.Failed[cur] = true
			left[1]--
		case se.Name.Local == "skipped" && cur != "":
			left[2]--
		case se.Name.Local == "failure" || se.Name.Local == "skipped":
			return SwiftXUnit{}, fmt.Errorf("a %s element outside a case", se.Name.Local)
		}
	}
	if left != [3]int{} || len(x.Cases) == 0 {
		return SwiftXUnit{}, fmt.Errorf("the report's counts differ from its cases, or it has none")
	}
	return x, nil
}
