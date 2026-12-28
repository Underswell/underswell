package webui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"sync/atomic"
)

// Bundle is an external console bundle: the closed console v2's files, read whole from their directory at the start,
// and their build. The open binary serves a bundle only from these bytes.
type Bundle struct {
	build string
	files map[string][]byte // by path under the bundle's directory
}

// Build is the bundle's build, in the form of the package's Build.
func (b *Bundle) Build() string { return b.build }

// maxFiles and maxBytes bound a bundle: an Angular console is a few megabytes in a few dozen files.
var maxFiles, maxBytes = 4096, int64(64 << 20)

// bundlePath is a bundle file's path: segments of letters, digits, dot, underscore and hyphen.
var bundlePath = regexp.MustCompile("^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$")

var inUse atomic.Pointer[Bundle]

// Use makes b the console served at /app/ and named by Build; nil is the embedded console. The server calls it once,
// before it serves.
func Use(b *Bundle) { inUse.Store(b) }

// Placed says whether an external console is served at /app/.
func Placed() bool { return inUse.Load() != nil }

// Load reads the bundle under dir whole and returns it when its build is want. It refuses the whole bundle when an
// entry is neither a directory nor a regular file (a symbolic link is neither), when a path is outside bundlePath,
// past maxFiles files or maxBytes bytes, without index.html at the top, and when the build is not want. Every read
// goes through an os.Root at dir: none leaves it.
func Load(dir, want string) (*Bundle, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("console bundle: %w", err)
	}
	defer root.Close()
	count, size := 0, int64(0)
	build, files, err := walkBuild(root.FS(), ".", func(name string, d fs.DirEntry) error {
		switch {
		case !bundlePath.MatchString(name):
			return errors.New("console bundle: a path outside [A-Za-z0-9._-] segments")
		case d.IsDir():
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("console bundle: %s is not a regular file", name)
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("console bundle: %w", err)
		}
		count, size = count+1, size+info.Size()
		if count > maxFiles || size > maxBytes {
			return fmt.Errorf("console bundle: over %d files or %d bytes", maxFiles, maxBytes)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if _, ok := files["index.html"]; !ok {
		return nil, errors.New("console bundle: no index.html at the top")
	}
	if build != want {
		return nil, fmt.Errorf("console bundle: build %s, want %s", build, want)
	}
	return &Bundle{build: build, files: files}, nil
}
