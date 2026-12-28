package prep

import (
	"errors"
	"strings"
)

// goTreeSums refuses a module of the download cache t (the cache/download directory of the module cache, read through the cacheTree
// and so through no link, every file by the descriptor it was opened as) whose hash, written by go next to the module as
// <version>.ziphash, is no line of sums: go does not add that line to go.sum when the sum database is off, so a module the lock
// does not name would be prepared unchecked. A cache that is not there (a nil cacheTree) holds no module. A module zip with no hash
// file is refused too: it would be prepared with nothing to compare. With drop, a module whose go.mod line alone is in sums is
// listed there instead, when goDroppable passes it: the caller removes it.
func goTreeSums(t cacheTree, sums map[string]string, drop *[]goDrop) error {
	if t == nil {
		return nil
	}
	return goTreeDir(t, "", sums, drop)
}

func goTreeDir(t cacheTree, prefix string, sums map[string]string, drop *[]goDrop) error {
	es, err := t.Entries()
	if err != nil {
		return err
	}
	kinds := map[string]entKind{}
	for _, e := range es {
		kinds[e.Name] = e.Kind
	}
	// go lays a module out as <escaped path>/@v/<escaped version>.ziphash and a path element holds no @: only a name in an @v
	// directory is a hash; every directory elsewhere is part of a module path, whatever its name.
	atV := strings.HasSuffix(prefix, "/@v/")
	for _, e := range es {
		rel := prefix + e.Name
		switch {
		case e.Kind == kindDir && !(atV && strings.HasSuffix(e.Name, ".ziphash")):
			sub, err := t.Sub(e.Name)
			if err == nil {
				err = goTreeDir(sub, rel+"/", sums, drop)
				sub.Close()
			}
			if err != nil {
				return err
			}
			continue
		case strings.HasSuffix(e.Name, ".ziphash") && e.Kind != kindFile:
			return errors.New("the module cache holds a hash that is no regular file: " + rel)
		}
		if strings.HasSuffix(e.Name, ".zip") && !goLists(kinds, e.Name+"hash") {
			return errors.New("the module cache holds a module zip without its hash, which go.sum cannot be compared with: " + rel)
		}
		if !strings.HasSuffix(e.Name, ".ziphash") {
			continue
		}
		mod, file, ok := strings.Cut(rel, "/@v/")
		mod, ok1 := goUnescape(mod)
		ver, ok2 := goUnescape(strings.TrimSuffix(file, ".ziphash"))
		if !ok || !ok1 || !ok2 || strings.Contains(file, "/") {
			return errors.New("the module cache holds a file the preparation does not read: " + rel)
		}
		raw, err := t.Read(e.Name)
		if err != nil {
			return err
		}
		h, ok := sums[mod+" "+ver]
		if ok && h == strings.TrimSpace(string(raw)) {
			continue
		}
		d := goDrop{strings.TrimSuffix(prefix, "/@v/"), strings.TrimSuffix(file, ".ziphash"), mod + " " + ver}
		if err := goLeftOut(t, kinds, sums, d, drop); err != nil {
			return err
		}
	}
	return nil
}
