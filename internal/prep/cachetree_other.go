//go:build !linux

package prep

// openRoot is the cache root for a host with no openat: the path walked with Lstat.
func openRoot(root string) (cacheTree, error) { return openLstatRoot(root) }
