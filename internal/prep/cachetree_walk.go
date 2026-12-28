package prep

import (
	"errors"
	"strings"
)

// openTree is the walk: the cache root, then each component of rel below it, each opened relative to the directory before
// it, no component followed as a link, the root included; with create a missing component is made first. A component that
// is a link or a file is an error naming rel; without create a missing component ends the walk with a nil cacheTree and no
// error. Every use of a cache path goes through it, so what is validated is what is acted on.
func openTree(root, rel string, create bool) (cacheTree, error) {
	t, err := openRoot(root)
	if err != nil {
		switch {
		case errors.Is(err, errNotDir):
			return nil, errors.New("prep: the cache " + root + " is not a directory")
		case errors.Is(err, errAbsent):
			return nil, errors.New("prep: the cache " + root + " is not there")
		}
		return nil, errors.New("prep: " + root + ": " + err.Error())
	}
	if rel == "" || rel == "." {
		return t, nil
	}
	for _, c := range strings.Split(rel, "/") {
		var next cacheTree
		if create {
			next, err = t.Mkdir(c)
		} else {
			next, err = t.Sub(c)
		}
		t.Close()
		switch {
		case err == nil:
			t = next
		case errors.Is(err, errAbsent) && !create:
			return nil, nil
		case errors.Is(err, errNotDir):
			return nil, errors.New("prep: " + rel + " exists in the cache and is not a directory")
		default:
			return nil, errors.New("prep: " + rel + ": " + err.Error())
		}
	}
	return t, nil
}

// closeTree closes a cacheTree that may be nil.
func closeTree(t cacheTree) {
	if t != nil {
		t.Close()
	}
}
