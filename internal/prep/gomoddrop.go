package prep

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// goDropModules removes each module of drop from the module cache m: the extracted directory, the zip, its hash and its
// lock; .mod and .info stay, go reads them. It follows no link, and gives the names, or the first error.
func goDropModules(m cacheTree, drop []goDrop) ([]string, error) {
	var names []string
	for _, d := range drop {
		if err := goDropModule(m, d); err != nil {
			return nil, errors.New(d.Name + " was not removed from the module cache: " + err.Error())
		}
		names = append(names, d.Name)
	}
	return names, nil
}

func goDropModule(m cacheTree, d goDrop) error {
	full := d.Path + "@" + d.Version
	dir, err := goSubDir(m, path.Dir(full))
	if err == nil {
		var x cacheTree
		if x, err = dir.Sub(path.Base(full)); err == nil {
			x.Close()
			err = dir.Remove(path.Base(full))
		}
		dir.Close()
	}
	if err != nil && !errors.Is(err, errAbsent) {
		return err
	}
	v, err := goSubDir(m, "cache/download/"+d.Path+"/@v")
	if err != nil {
		return err
	}
	defer v.Close()
	for _, s := range []string{".zip", ".ziphash", ".lock"} {
		if err := v.Remove(d.Version + s); err != nil {
			return err
		}
	}
	return nil
}

// goSubDir opens the directory rel below t, which stays open: errAbsent when a part is not there, errNotDir for a link or
// a file.
func goSubDir(t cacheTree, rel string) (cacheTree, error) {
	var cur cacheTree
	for _, c := range strings.Split(rel, "/") {
		from := t
		if cur != nil {
			from = cur
		}
		next, err := from.Sub(c)
		closeTree(cur)
		if err != nil {
			return nil, err
		}
		cur = next
	}
	return cur, nil
}

// goDroppedHead starts that line; the preparation's record looks for it in uw-prep's output.
const goDroppedHead = "left out of the cache, as go.sum names only their go.mod ("

// GoDroppedNotice names the removed modules in one line of bounded length: 20 names of at most 100 bytes, quoted.
func GoDroppedNotice(names []string) string {
	s := fmt.Sprintf(goDroppedHead+"%d):", len(names))
	for _, n := range names[:min(len(names), 20)] {
		s += fmt.Sprintf(" %q", n[:min(len(n), 100)])
	}
	if more := len(names) - 20; more > 0 {
		s += fmt.Sprintf(" and %d more", more)
	}
	return s
}
