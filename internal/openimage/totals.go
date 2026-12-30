package openimage

import (
	"encoding/xml"
	"strconv"
)

// agrees says that the totals which each suite declares are those of its cases. One not declared says nothing.
func agrees(data string) bool {
	type suite struct{ said, n map[string]int }
	var open []suite
	of := map[string]bool{} // what the case at hand holds
	for d := xmlDecoder(data); ; {
		t, err := d.Token()
		if err != nil {
			return true // a report that cannot be read is told by its reader
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "testsuite":
				s := suite{map[string]int{}, map[string]int{}}
				for _, a := range e.Attr {
					if v, err := strconv.Atoi(a.Value); err == nil {
						s.said[a.Name.Local] = v
					}
				}
				open = append(open, s)
			case "testcase":
				of = map[string]bool{}
			case "failure", "error", "skipped":
				of[e.Name.Local] = true
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "testcase":
				of["bad"] = of["failure"] || of["error"]
				for _, s := range open {
					s.n[declared]++
					for key, held := range map[string]string{"failures": "failure", "errors": "error", "skipped": "skipped", "bad": "bad"} {
						if of[held] {
							s.n[key]++
						}
					}
				}
				of = map[string]bool{}
			case "testsuite":
				if len(open) == 0 {
					continue
				}
				s := open[len(open)-1]
				open = open[:len(open)-1]
				f, both := s.said["failures"]
				x, too := s.said["errors"]
				for _, key := range []string{declared, "skipped", "failures", "errors"} {
					if v, ok := s.said[key]; ok && v != s.n[key] && !(both && too && (key == "failures" || key == "errors")) {
						return false
					}
				}
				if both && too && f+x != s.n["bad"] {
					return false
				}
			}
		}
	}
}
