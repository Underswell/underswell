package runner

import "io/fs"

// fileOwner has no Unix owner to report on Windows. The Darwin workspace checks that call it are
// gated by runtime.GOOS and never run here; a call fails closed.
func fileOwner(fs.FileInfo) (uid uint32, dev uint64, ok bool) {
	return 0, 0, false
}
