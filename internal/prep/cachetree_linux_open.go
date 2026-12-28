//go:build linux

package prep

import (
	"os"
	"slices"

	"golang.org/x/sys/unix"
)

// openRoot is the cache root, opened with no-follow.
func openRoot(root string) (cacheTree, error) {
	fd, err := unix.Open(root, pathFlags, 0)
	if err != nil {
		return nil, treeErr(err)
	}
	return fdTree{fd}, nil
}

func (t fdTree) Entries() ([]treeEnt, error) {
	fd, err := unix.Openat(t.fd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "dir")
	names, err := f.Readdirnames(-1)
	f.Close()
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	out := make([]treeEnt, 0, len(names))
	for _, n := range names {
		var st unix.Stat_t
		if err := unix.Fstatat(t.fd, n, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return nil, err
		}
		k := kindOther
		switch st.Mode & unix.S_IFMT {
		case unix.S_IFDIR:
			k = kindDir
		case unix.S_IFREG:
			k = kindFile
		}
		out = append(out, treeEnt{n, k})
	}
	return out, nil
}
