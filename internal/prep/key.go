package prep

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// File is one input of a preparation: its repository path, git mode and blob id.
type File struct{ Path, Mode, Blob string }

// KeyInput is everything a preparation depends on (design 4.4): the ecosystem, the build tool and its version, the
// recipe's version, the composed image's Id, the revision of the enabled package sources, and the input files.
type KeyInput struct {
	Ecosystem, Tool, ToolVersion, Recipe, ComposedID, SourcesRevision string
	Files                                                             []File
}

// Key is the preparation key: the sha256 of one line per field, name=value, then one line per input file sorted by
// path, mode blob path. A value or path holding a newline is refused, so two inputs never encode alike. The key is
// recomputed by the verifier from the snapshot's inputs.
func Key(in KeyInput) (string, error) {
	fields := [][2]string{{"ecosystem", in.Ecosystem}, {"tool", in.Tool}, {"tool-version", in.ToolVersion}, {"recipe", in.Recipe},
		{"composed", in.ComposedID}, {"sources", in.SourcesRevision}}
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(f[0] + "=" + f[1] + nl)
	}
	files := slices.Clone(in.Files)
	slices.SortFunc(files, func(x, y File) int { return strings.Compare(x.Path, y.Path) })
	for i, f := range files {
		if i > 0 && files[i-1].Path == f.Path {
			return "", errors.New("prep: the input " + f.Path + " is listed twice")
		}
		b.WriteString("file=" + f.Mode + " " + f.Blob + " " + f.Path + nl)
	}
	if strings.Count(b.String(), nl) != len(fields)+len(files) {
		return "", errors.New("prep: a key field or input path holds a newline")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:]), nil
}

var projectName = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,39}$")

// Volume is the cache volume of a project and a key: uw-deps-<project>-<the key's first 12 hex digits>, labelled with
// the whole key and checked against it before every use.
func Volume(project, key string) (string, error) {
	if !projectName.MatchString(project) || len(key) != 64 || strings.Trim(key, "0123456789abcdef") != "" {
		return "", errors.New("prep: no cache volume for project " + project)
	}
	return "uw-deps-" + project + "-" + key[:12], nil
}

// nl is the newline.
const nl = string(rune(10))
