package prep

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Entry is one file of a prepared cache: its path in the cache, its mode and the sha256 of its content.
type Entry struct {
	Path   string
	Mode   uint32
	SHA256 string
}

// bookkeeping are the file names a resolver rewrites with timestamps on every run (Maven Resolver's
// _remote.repositories and resolver-status.properties, Maven's *.lastUpdated; Gradle's *.lock and gc.properties):
// they change between two preparations of the same inputs (SPIKE-REPORT section 6 item 12).
func bookkeeping(p string) bool {
	name := path.Base(p)
	return name == "_remote.repositories" || name == "resolver-status.properties" || name == "gc.properties" ||
		strings.HasSuffix(name, ".lastUpdated") || strings.HasSuffix(name, ".lock")
}

// volatile are two kinds of file that differ between two preparations of the same inputs although the artifacts are
// the same (networked proofs N5): Gradle's metadata caches, caches/modules-2/ metadata-*/*.bin, and the bytecode
// Python writes at install, __pycache__/*.pyc. Both stay in the content digest and in the count of artifacts; only
// the artifact digest leaves them out.
func volatile(p string) bool {
	name, dir := path.Base(p), strings.Split(path.Dir(p), "/")
	n := len(dir)
	if strings.HasSuffix(name, ".pyc") && n > 0 && dir[n-1] == "__pycache__" {
		return true
	}
	return strings.HasSuffix(name, ".bin") && n > 2 && strings.HasPrefix(dir[n-1], "metadata-") && dir[n-2] == "modules-2" && dir[n-3] == "caches"
}

// ContentDigest is the whole-content digest of a cache, recorded when it is written and checked before every use.
func ContentDigest(es []Entry) (string, error) { return digest(es, false) }

// ArtifactDigest is the same digest without the resolver's bookkeeping files and the volatile files: equal for two
// preparations that fetched the same artifacts, so a preparation's reproducibility can be recorded.
func ArtifactDigest(es []Entry) (string, error) { return digest(es, true) }

func digest(es []Entry, skip bool) (string, error) {
	es = slices.Clone(es)
	slices.SortFunc(es, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	var b strings.Builder
	for i, e := range es {
		if strings.Contains(e.Path, nl) || i > 0 && es[i-1].Path == e.Path || len(e.SHA256) != 64 {
			return "", &InvalidCache{"prep: the cache entry " + fmt.Sprintf("%q", e.Path) + " is malformed or repeated"}
		}
		if !skip || !bookkeeping(e.Path) && !volatile(e.Path) {
			fmt.Fprintf(&b, "%o %s %s%s", e.Mode, e.SHA256, e.Path, nl)
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
