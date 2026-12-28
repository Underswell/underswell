package tdd

import (
	"fmt"
	"maps"
	"slices"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// KindExpectedFiles names the input in its refusals.
const KindExpectedFiles = "tdd-expected-files"

// Absent marks a path the candidate must not contain.
const Absent = "absent"

// ExpectedFiles is the one-step product's optional input: each changed path and its final digest or Absent.
type ExpectedFiles struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"expected_files"`
}

func (e ExpectedFiles) validate() error {
	var ps problems
	ps.version(e.Version)
	paths := slices.Sorted(maps.Keys(e.Files))
	switch {
	case len(paths) == 0:
		ps.add("expected files are missing or empty")
	case slices.Contains(paths, writepaths.All):
		ps.add("expected files may not name the whole worktree")
	default:
		if err := writepaths.Check(paths); err != nil {
			ps.add("expected files: %v", err)
		}
	}
	for _, p := range paths {
		if v := e.Files[p]; v != Absent && !digestPattern.MatchString(v) {
			ps.add("expected file %q has %q, not a sha256 digest or %q", p, v, Absent)
		}
	}
	return e.refuseDirectoryKeys(ps)
}

// DecodeExpectedFiles reads the input strictly (decode), then checks each path and value.
func DecodeExpectedFiles(raw []byte) (ExpectedFiles, error) {
	return decode[ExpectedFiles](KindExpectedFiles, raw)
}

// ExpectedInput registers ExpectedFiles as the product's optional input. It narrows no write path:
// step 1 keeps the whole worktree, so its argv is unchanged.
func ExpectedInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeExpectedFiles(raw); return err },
		Writes: func(raw []byte, step int) ([]string, error) {
			if _, err := DecodeExpectedFiles(raw); err != nil {
				return nil, err
			}
			if step != 0 {
				return nil, fmt.Errorf("the TDD product has no step %d", step+1)
			}
			return []string{writepaths.All}, nil
		},
		Optional: true,
	}
}

// Row 79 (docs/findings/mvp-recorded-limits.md): an expected-files key ending in "/" is refused. (checked)
func (e ExpectedFiles) refuseDirectoryKeys(ps problems) error {
	for _, p := range slices.Sorted(maps.Keys(e.Files)) {
		if p != "" && p[len(p)-1] == '/' {
			ps.add("expected file %q ends in \"/\": it names a directory, not a file", p)
		}
	}
	return ps.err()
}
