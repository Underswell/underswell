package tdd

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Skip is one skipped event of a run, its parts as the decoder gave them: Group marks a group of cases that the
// stream writer added, not a test. No gate takes a recorded name apart.
type Skip struct {
	Package string
	Test    string
	Group   bool
}

func (s Skip) name() string { return s.Package + "." + s.Test }

// SkipSet is what a run that skips records beside the names: one record for each skipped event, in order, and every
// package the stream names.
type SkipSet struct {
	Records  []Skip
	Packages []string
}

// groupEvent is the OutputType of the skip event of a synthetic group. go test writes none on a skip.
const groupEvent = "group"

// parseSkips reads the skip records of a go test -json stream; nil when it skips nothing.
func parseSkips(stream []byte) *SkipSet {
	var out SkipSet
	for _, line := range bytes.Split(stream, []byte(profileNL)) {
		var ev event
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil || ev.Package == "" {
			continue
		}
		if !slices.Contains(out.Packages, ev.Package) {
			out.Packages = append(out.Packages, ev.Package)
		}
		if ev.Test != "" && ev.Action == "skip" {
			out.Records = append(out.Records, Skip{ev.Package, ev.Test, ev.OutputType == groupEvent})
		}
	}
	if len(out.Records) == 0 {
		return nil
	}
	return &out
}

// skipsOf is the records of r and the packages it names; a result with none, such as an older one, gives none.
func skipsOf(r Payload) SkipSet {
	if r.Skips == nil {
		return SkipSet{}
	}
	return *r.Skips
}

// unrecorded reports whether r skips a name that no record holds. Such a skip is refused, as before the records.
func unrecorded(r Payload) bool {
	records := skipsOf(r).Records
	return slices.ContainsFunc(r.Skipped, func(name string) bool {
		return !slices.ContainsFunc(records, func(s Skip) bool { return s.name() == name })
	})
}
