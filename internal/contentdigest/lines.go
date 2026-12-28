package contentdigest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// entry is one file of a stream: its git mode and the sha256 of its content.
type entry struct{ mode, sum string }

// digestOf is "sha256:" and the sha256 of the sorted lines of files.
func digestOf(files map[string]entry) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var lines strings.Builder
	for _, p := range paths {
		fmt.Fprintln(&lines, files[p].mode, p, files[p].sum)
	}
	sum := sha256.Sum256([]byte(lines.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func holdsAFile(dir string, files map[string]entry) bool {
	if files[dir].mode == ModeGitlink {
		return true
	}
	for p := range files {
		if strings.HasPrefix(p, dir+"/") {
			return true
		}
	}
	return false
}
