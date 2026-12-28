package wire

import (
	"errors"
	"fmt"
)

// Match checks that the delivery carries exactly the bytes of every present artifact of r, within
// the job's artifact limit.
func (d Delivery) Match(r Result, limit int64) error {
	sent := map[string][]byte{}
	var total int64
	for _, a := range d.Artifacts {
		if _, dup := sent[a.Path]; dup {
			return fmt.Errorf("vessel: artifact %s is sent twice", a.Path)
		}
		sent[a.Path] = a.Bytes
		total += int64(len(a.Bytes))
	}
	if total > limit {
		return errors.New("vessel: the artifacts exceed the job's limit")
	}
	present := 0
	for _, a := range r.Artifacts {
		if a.Status != Present {
			continue
		}
		present++
		b, ok := sent[a.Path]
		if !ok || int64(len(b)) != a.Size || Sum(b) != a.SHA256 {
			return fmt.Errorf("vessel: artifact %s does not match its manifest entry", a.Path)
		}
	}
	if present != len(sent) {
		return errors.New("vessel: the delivery carries an artifact the manifest does not list as present")
	}
	return nil
}

// EvidenceComplete reports whether every required artifact of x is present in r.
func (r Result) EvidenceComplete(x Execution) bool {
	for _, e := range x.ExpectedArtifacts {
		for _, a := range r.Artifacts {
			if a.Path == e.Path && e.Required && a.Status != Present {
				return false
			}
		}
	}
	return true
}
