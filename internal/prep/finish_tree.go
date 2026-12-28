package prep

import "io/fs"

// prune removes from t every entry the recipe does not keep and returns the slash paths of the regular files it keeps; t is
// the directory prefix below the cache root.
func prune(t cacheTree, prefix string, r Recipe) ([]string, error) {
	es, err := t.Entries()
	var kept []string
	for _, e := range es {
		rel := prefix + e.Name
		switch {
		case err != nil:
		case e.Kind == kindDir && !r.KeepsDir(rel):
			err = t.Remove(e.Name)
		case e.Kind == kindDir:
			var sub cacheTree
			if sub, err = t.Sub(e.Name); err == nil {
				var k []string
				k, err = prune(sub, rel+"/", r)
				kept = append(kept, k...)
				sub.Close()
			}
		case e.Kind != kindFile || !r.Keeps(rel):
			err = t.Remove(e.Name)
		default:
			kept = append(kept, rel)
		}
	}
	return kept, err
}

// readable is the mode every user may read: chmod a+rX of the permission it has.
func readable(dir bool, perm fs.FileMode) fs.FileMode {
	m := perm | 0o444
	if dir || m&0o111 != 0 {
		m |= 0o111
	}
	return m
}

// makeReadable gives every entry below t the mode readable, each through the descriptor it opened: a directory is changed
// before it is read, as a cache whose directory a recipe left unreadable must still be read.
func makeReadable(t cacheTree) error {
	es, err := t.Entries()
	for _, e := range es {
		if err != nil {
			break
		}
		if e.Kind != kindDir {
			err = t.Fix(e.Name, readable)
			continue
		}
		var sub cacheTree
		if sub, err = t.Sub(e.Name); err == nil {
			if err = sub.Fix(".", readable); err == nil {
				err = makeReadable(sub)
			}
			sub.Close()
		}
	}
	return err
}
