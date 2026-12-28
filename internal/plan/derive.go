package plan

import (
	"bytes"
	"crypto/sha256"
	"fmt"

	"underswell/internal/writepaths"
)

// The Planner may leave its digests to the core.
const (
	// Derived is a base digest the plan leaves to Derive.
	Derived = "derived"
	// AfterToken starts a placeholder for an expected sum: the JSON string "*after:PATH".
	AfterToken = `"*after:`
)

// PLD2: the digests are derived from the plan's own files. (checked)
func (p Plan) Derive(dir map[string][]byte) map[string]map[string]string {
	derived := make(map[string]map[string]string)
	latest := make(map[string]string)
	for _, entry := range p.Chain() {
		bases := make(map[string]string, len(entry.Bases))
		for path := range entry.Bases {
			file := BaseFile(path)
			missingDigest := Absent
			if label, ok := latest[path]; ok {
				file = AfterFile(label, path)
				missingDigest = Pending
			}
			if data, ok := dir[file]; ok {
				bases[path] = digest(data)
			} else {
				bases[path] = missingDigest
			}
		}
		derived[entry.Label] = bases
		for path := range entry.Bases {
			latest[path] = entry.Label
		}
	}
	return derived
}

func digest(data []byte) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256(data))
}

// Resolve replaces after placeholders with digests of the entry's own after files, and sorts its lists of names.
func Resolve(dir map[string][]byte, label string, input []byte) ([]byte, error) {
	token := []byte(AfterToken)
	start := bytes.Index(input, token)
	if start < 0 {
		return inOrder(input), nil
	}
	var output []byte
	for start >= 0 {
		pathStart := start + len(token)
		end := bytes.IndexByte(input[pathStart:], '"')
		if end < 0 {
			return nil, fmt.Errorf("entry %q: after placeholder has no closing quote", label)
		}
		end += pathStart
		path := string(input[pathStart:end])
		for i := 0; i < len(path); i++ {
			if c := path[i]; c <= ' ' || c > '~' || c == '\\' {
				return nil, fmt.Errorf("entry %q: invalid after path %q", label, path)
			}
		}
		if err := writepaths.Check([]string{path}); err != nil {
			return nil, fmt.Errorf("entry %q: invalid after path: %w", label, err)
		}
		data, ok := dir[AfterFile(label, path)]
		if !ok {
			return nil, fmt.Errorf("entry %q: missing after file for %q", label, path)
		}
		output = append(output, input[:start]...)
		output = append(output, '"')
		output = append(output, digest(data)...)
		output = append(output, '"')
		input = input[end+1:]
		start = bytes.Index(input, token)
	}
	return inOrder(append(output, input...)), nil
}
