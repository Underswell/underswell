package prep

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"

	"underswell/internal/sandbox"
)

// InvalidCache is a finding that a cache listing that read to its end holds an entry the sandbox may not read: it is a fact
// about the volume's content, unlike a listing that failed to read, which says nothing about it.
type InvalidCache struct{ Msg string }

func (e *InvalidCache) Error() string { return e.Msg }

// ReadCache reads the list container's tar of a finished cache: one Entry per regular file (its path, its permission
// bits and the sha256 of its content) and their total size. A link or any other kind of entry, a path that is not
// clean, a file not readable by every user or a directory not open to every user is refused: the sandbox and the
// verifier read the cache as other users, and nothing in it may point outside it.
func ReadCache(r io.Reader) ([]Entry, int64, error) {
	es, _, size, err := readCache(r)
	return es, size, err
}

// readCache is ReadCache that also returns the directories of the tar (the root left out): the digest holds files only.
func readCache(r io.Reader) ([]Entry, []string, int64, error) {
	t := tar.NewReader(r)
	var es []Entry
	var dirs []string
	var size int64
	for {
		h, err := t.Next()
		if err == io.EOF {
			isDir := map[string]bool{}
			for _, d := range dirs {
				isDir[d] = true
			}
			for _, e := range es {
				if isDir[e.Path] {
					return nil, nil, 0, &InvalidCache{"prep: the cache lists " + e.Path + " as a file and as a directory"}
				}
			}
			return es, dirs, size, nil
		}
		if err != nil {
			return nil, nil, 0, errors.New("prep: the cache listing does not read: " + err.Error())
		}
		name := strings.TrimPrefix(h.Name, "./")
		switch {
		case h.Typeflag == tar.TypeDir && h.Mode&0o555 == 0o555:
			if d := strings.TrimSuffix(name, "/"); d != "" && d != "." {
				if !inputPath(d) {
					return nil, nil, 0, &InvalidCache{"prep: the cache directory " + h.Name + " is not a clean relative path"}
				}
				dirs = append(dirs, d)
			}
			continue
		case h.Typeflag != tar.TypeReg || !inputPath(name) || h.Mode&0o444 != 0o444:
			return nil, nil, 0, &InvalidCache{"prep: the cache entry " + h.Name + " is not a regular file or directory readable by every user"}
		}
		sum := sha256.New()
		n, err := io.Copy(sum, t)
		if err != nil {
			return nil, nil, 0, errors.New("prep: the cache file " + name + " does not read: " + err.Error())
		}
		es, size = append(es, Entry{Path: name, Mode: uint32(h.Mode & 0o777), SHA256: hex.EncodeToString(sum.Sum(nil))}), size+n
	}
}

// artifacts is the number of entries that are not resolver bookkeeping.
func artifacts(es []Entry) int {
	n := 0
	for _, e := range es {
		if !bookkeeping(e.Path) {
			n++
		}
	}
	return n
}

// outCap bounds what is kept of each output stream of the preparation's container.
const outCap = 256 << 10

// list streams the list container's tar into ReadCache, and reads what follows the tar's end so that tar can finish.
func list(ctx context.Context, d sandbox.Docker, args []string) ([]Entry, int64, error) {
	es, _, size, err := listDirs(ctx, d, args)
	return es, size, err
}

// listDirs is list that also returns the directories of the listing.
func listDirs(ctx context.Context, d sandbox.Docker, args []string) ([]Entry, []string, int64, error) {
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		c, err := d.RunStreamed(ctx, pw, outCap, args...)
		if err == nil && c.ExitCode != 0 {
			err = errors.New("prep: the cache listing exited " + strconv.Itoa(c.ExitCode) + ": " + strings.TrimSpace(string(c.Stderr)))
		}
		pw.CloseWithError(err)
		done <- err
	}()
	es, dirs, size, err := readCache(pr)
	var bad *InvalidCache
	invalid := errors.As(err, &bad)
	if err == nil || invalid {
		// an invalid entry is a finding about the content only when the listing then ends well: its own failure comes first
		if _, cerr := io.Copy(io.Discard, pr); cerr != nil {
			err = cerr
		}
	}
	pr.CloseWithError(errors.New("prep: the cache listing was refused"))
	if lerr := <-done; lerr != nil && err == nil {
		err = lerr
	}
	if err != nil {
		return nil, nil, 0, err
	}
	return es, dirs, size, nil
}
