//go:build linux

package prep

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func (t fdTree) Read(name string) ([]byte, error) {
	fd, err := unix.Openat(t.fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if err == unix.ELOOP {
			return nil, errNotFile
		}
		return nil, treeErr(err)
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return nil, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return nil, errNotFile
	}
	return io.ReadAll(f)
}

func (t fdTree) Remove(name string) error {
	var st unix.Stat_t
	switch err := unix.Fstatat(t.fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); {
	case err == unix.ENOENT:
		return nil
	case err != nil:
		return err
	case st.Mode&unix.S_IFMT != unix.S_IFDIR:
		return unix.Unlinkat(t.fd, name, 0)
	}
	sub, err := t.Sub(name)
	if err != nil {
		return err
	}
	es, err := sub.Entries()
	for _, e := range es {
		if err == nil {
			err = sub.Remove(e.Name)
		}
	}
	sub.Close()
	if err != nil {
		return err
	}
	return unix.Unlinkat(t.fd, name, unix.AT_REMOVEDIR)
}

func (t fdTree) Fix(name string, f modeFix) error {
	fd, err := unix.Openat(t.fd, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return treeErr(err)
	}
	defer unix.Close(fd)
	return fixFd(fd, f)
}

func (t fdTree) Create(name string, b []byte) error {
	fd, err := unix.Openat(t.fd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), name)
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
