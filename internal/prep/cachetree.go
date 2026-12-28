package prep

import (
	"errors"
	"io/fs"
)

// A cacheTree is an open directory of a cache and the only way this package reads or changes a cache while it is prepared
// (EnsureDirs, CheckNoLinks, Finish, the Go module check): each operation names one entry of that directory, never a path,
// and never follows a link, so that the object a check looked at is the object that is then read, changed or removed.
// On linux it is a directory descriptor; elsewhere (no preparation runs there) it is a path walked with Lstat, which holds
// against no change made meanwhile.
type cacheTree interface {
	Sub(name string) (cacheTree, error)   // the directory name; errAbsent, or errNotDir for a link or a file
	Mkdir(name string) (cacheTree, error) // Sub, after making it mode 0755 (chmod, whatever the umask) when it is missing
	Entries() ([]treeEnt, error)          // every entry by name, with its kind
	Read(name string) ([]byte, error)     // the bytes of a regular file; errNotFile for anything else
	Remove(name string) error             // the entry and all below it, never through a link; an absent entry is fine
	Fix(name string, f modeFix) error     // change the mode of a directory or a regular file ("." is the cacheTree itself)
	Create(name string, b []byte) error   // a new regular file, mode 0644, which must not exist
	Close() error
}

// modeFix is the new permission of an entry from its kind and its permission now.
type modeFix func(dir bool, perm fs.FileMode) fs.FileMode

type treeEnt struct {
	Name string
	Kind entKind
}

type entKind int

const (
	kindOther entKind = iota
	kindFile
	kindDir
)

var (
	errAbsent  = errors.New("prep: the entry is not there")
	errNotDir  = errors.New("prep: the entry is not a directory")
	errNotFile = errors.New("prep: the entry is not a regular file")
)
