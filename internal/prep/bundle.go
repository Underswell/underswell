package prep

import (
	"bytes"
	"encoding/json"
	"errors"
	"path"
	"strings"
)

// Bundle is what the engine gives uw-prep on its standard input, so that no credential appears in docker run's
// arguments or environment (docker inspect shows both): the recipe's argv and environment, the rendered configuration
// files (written 0600 under /tmp/uw/ before the recipe runs), and the values to redact.
type Bundle struct {
	Argv    []string
	Env     []string // KEY=VALUE
	Files   []BundleFile
	Secrets []string
	Pairs   [][2]string // user and password
	// Keep and Drop are the recipe's: uw-prep lays the cache out by them (Finish) after the recipe succeeded. A bundle
	// without them leaves the cache as the recipe wrote it.
	Keep, Drop []string
	// Check is the recipe's: uw-prep runs that check after the recipe succeeded and before the cache is laid out.
	Check string
	// Dirs are the recipe's: uw-prep makes each of them exist as a directory after the cache is laid out (EnsureDirs).
	Dirs []string
}

// BundleFile is one rendered configuration file.
type BundleFile struct{ Path, Content string }

// DecodeBundle decodes a bundle and refuses one that would leak or escape: a credential in a word of the argv or in
// an environment value (Maven -X prints both; a credential lives only in a rendered file), an environment entry that
// is not KEY=VALUE, or a file path that is not a clean path under /tmp/uw/.
func DecodeBundle(raw []byte) (Bundle, *Redactor, error) {
	var b Bundle
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return Bundle{}, nil, errors.New("prep: the bundle does not decode: " + err.Error())
	}
	r, err := NewRedactor(b.Secrets, b.Pairs)
	if err != nil {
		return Bundle{}, nil, err
	}
	if len(b.Argv) == 0 || r.Leaks([]byte(strings.Join(b.Argv, " "))) {
		return Bundle{}, nil, errors.New("prep: the bundle's argv is empty or holds a credential")
	}
	for _, e := range b.Env {
		if k, _, ok := strings.Cut(e, "="); !ok || k == "" || r.Leaks([]byte(e)) {
			return Bundle{}, nil, errors.New("prep: an environment entry is not KEY=VALUE or holds a credential")
		}
	}
	if b.Check != "" && b.Check != "go" {
		return Bundle{}, nil, errors.New("prep: the bundle names a check uw-prep does not know")
	}
	if err := CheckDirs(b.Dirs, b.Keep, b.Drop); err != nil {
		return Bundle{}, nil, err
	}
	for _, f := range b.Files {
		if !strings.HasPrefix(f.Path, "/tmp/uw/") || path.Clean(f.Path) != f.Path {
			return Bundle{}, nil, errors.New("prep: the bundle file " + f.Path + " is not a clean path under /tmp/uw/")
		}
	}
	return b, r, nil
}
