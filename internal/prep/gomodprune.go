package prep

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

// goDrop is a module version to leave out of the cache: its path and version as the cache escapes them, and its name.
type goDrop struct{ Path, Version, Name string }

// goModHash is the hash of a /go.mod line of go.sum: go's h1 of the one file go.mod.
func goModHash(mod []byte) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%x  go.mod"+nl, sha256.Sum256(mod)))
	return "h1:" + base64.StdEncoding.EncodeToString(sum[:])
}

// goLeftOut lists in drop the module d, whose zip no line of sums names with its hash. It refuses it when sums has a line
// for the zip (another hash), none for its go.mod, when drop is nil, or when goDroppable does not pass it.
func goLeftOut(t cacheTree, kinds map[string]entKind, sums map[string]string, d goDrop, drop *[]goDrop) error {
	refused := "the download supplied " + d.Name + ", which go.sum does not name with that hash"
	_, named := sums[d.Name]
	want, only := sums[d.Name+goModSuffix]
	if named || !only || drop == nil {
		return errors.New(refused)
	}
	if err := goDroppable(t, kinds, d.Version, want); err != nil {
		return errors.New(refused + ", and it is not left out: " + err.Error())
	}
	*drop = append(*drop, d)
	return nil
}

// goDroppable says why the version ver of the @v directory t, listed in kinds, cannot be left out: only the one state a
// finished download leaves passes, a zip, no unfinished extraction and a .mod file whose hash is want, go.sum's.
func goDroppable(t cacheTree, kinds map[string]entKind, ver, want string) error {
	switch {
	case kinds[ver+".zip"] != kindFile:
		return errors.New("it has no module zip")
	case goLists(kinds, ver+".partial"):
		return errors.New("its extraction is unfinished")
	case goLists(kinds, ver+".lock") && kinds[ver+".lock"] != kindFile:
		return errors.New("its lock is no regular file")
	}
	raw, err := t.Read(ver + ".mod")
	if err != nil {
		return errors.New("its .mod file is not read: " + err.Error())
	}
	if goModHash(raw) != want {
		return errors.New("its .mod file is not the one go.sum names")
	}
	return nil
}

// goLists says whether the directory that kinds lists holds name.
func goLists(kinds map[string]entKind, name string) bool {
	_, ok := kinds[name]
	return ok
}
