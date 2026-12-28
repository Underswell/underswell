package prep

import (
	"maps"
	"path"
	"slices"
	"strings"
)

// layFeedTree copies each package of the global packages folder to its place in the flat feed.
func layFeedTree(root cacheTree, kept []string) error {
	feed, err := Feed(kept)
	if err != nil {
		return err
	}
	dst, err := root.Mkdir("nuget-feed")
	if err != nil {
		return err
	}
	defer dst.Close()
	for _, from := range slices.Sorted(maps.Keys(feed)) {
		raw, err := readIn(root, from)
		if err != nil {
			return err
		}
		if err := dst.Create(strings.TrimPrefix(feed[from], "nuget-feed/"), raw); err != nil {
			return err
		}
	}
	return nil
}

// readIn is the bytes of the regular file at the slash path rel below t, read through no link.
func readIn(t cacheTree, rel string) ([]byte, error) {
	dir, name := path.Split(rel)
	if dir != "" {
		sub, err := openRelTree(t, strings.TrimSuffix(dir, "/"))
		if err != nil {
			return nil, err
		}
		defer sub.Close()
		t = sub
	}
	return t.Read(name)
}

// openRelTree is the directory rel below t, opened component by component with no-follow; the result is the caller's to close.
func openRelTree(t cacheTree, rel string) (cacheTree, error) {
	cur, owned := t, false
	for _, c := range strings.Split(rel, "/") {
		next, err := cur.Sub(c)
		if owned {
			cur.Close()
		}
		if err != nil {
			return nil, err
		}
		cur, owned = next, true
	}
	return cur, nil
}
