package prep

import (
	"encoding/json"
	"errors"
	"strings"
)

// lockPkg is one pinned distribution of a lock file: name, exact version, environment marker, hashes and, where the
// lock lists them, the file names of its wheels. unsure: a marker on it or on an edge to it, or an unexpected shape.
type lockPkg struct {
	name, version, marker string
	hashes, wheels        []string
	unsure                bool
}

// pipfileLock reads the default and develop packages of a Pipfile.lock; git, path, file and editable entries are not
// from a package index and are refused.
func pipfileLock(data []byte) ([]lockPkg, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, err
	}
	var out []lockPkg
	for _, sec := range []string{"default", "develop"} {
		var ps map[string]struct {
			Version, Markers, Git, Path, File string
			Hashes                            []string
			Editable                          bool
		}
		if len(top[sec]) > 0 {
			if err := json.Unmarshal(top[sec], &ps); err != nil {
				return nil, err
			}
		}
		for name, p := range ps {
			if p.Git != "" || p.Path != "" || p.File != "" || p.Editable {
				return nil, errors.New(name + " is not from a package index")
			}
			out = append(out, lockPkg{name, strings.TrimPrefix(p.Version, "=="), p.Markers, p.Hashes, nil, false})
		}
	}
	return out, nil
}
