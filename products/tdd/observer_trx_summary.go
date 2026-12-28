package tdd

import (
	"bytes"
	"encoding/xml"
	"strings"
)

// trxSummary reads the outcome and the counters of the one ResultSummary of a report that trxRead accepted.
func trxSummary(raw []byte) (outcome string, counters map[string]string, ok bool) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	var stack []string
	summaries, blocks := 0, 0
	counters = map[string]string{}
	for tok, err := d.Token(); err == nil; tok, err = d.Token() {
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			switch strings.Join(stack, "/") {
			case "TestRun/ResultSummary":
				summaries++
				outcome = trxAttr(t, "outcome")
			case "TestRun/ResultSummary/Counters":
				blocks++
				for _, a := range t.Attr {
					counters[a.Name.Local] = a.Value
				}
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	return outcome, counters, summaries == 1 && blocks == 1
}
