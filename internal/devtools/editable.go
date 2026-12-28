package devtools

import (
	"fmt"

	"underswell/internal/writepaths"
)

// MaxEdit is the largest file replace_text edits.
const MaxEdit = 4 << 20

// editable resolves and reads a file to edit in place, refusing what Write refuses,
// a file that is not regular and a file above MaxEdit.
func (t *Tools) editable(path string) (string, []byte, error) {
	rel, err := t.locate(path)
	if err != nil {
		return "", nil, err
	}
	if inGitDir(rel) {
		return "", nil, refuse(EdgeGitDirWrite, "%s is inside a .git directory", path)
	}
	if !writepaths.Allows(t.writes, rel) {
		return "", nil, refuse(EdgeWritePath, "%s resolves to %s, outside this step's write paths %q", path, rel, t.writes)
	}
	info, err := t.rt.Lstat(rel)
	if err != nil {
		return "", nil, t.classify(err)
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > MaxEdit {
		return "", nil, refuse(EdgeTooLarge, "%s is %d bytes, the cap is %d", path, info.Size(), MaxEdit)
	}
	data, err := t.rt.ReadFile(rel)
	if err != nil {
		return "", nil, t.classify(err)
	}
	return rel, data, nil
}
