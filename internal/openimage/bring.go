package openimage

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Bring puts the whole folder, as it is, into /project of the container: history, untracked files, installed
// dependencies, modes, links and empty folders, all owned by the user dev of the base image. It returns a line for every
// thing that does not come through.
func (d Docker) Bring(ctx context.Context, container, folder string) ([]string, error) {
	root, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, errors.New(folder + " is not a folder")
	}
	r, w := io.Pipe()
	var left []string
	done := make(chan error, 1)
	go func() {
		var err error
		left, err = pack(w, root)
		w.CloseWithError(err)
		done <- err
	}()
	_, err = d.run(ctx, r, "exec", "--interactive", container, "tar", "-xpf", "-", "-C", ProjectDir)
	r.CloseWithError(io.ErrClosedPipe) // ends pack when docker ended first
	if packed := <-done; packed != nil && !errors.Is(packed, io.ErrClosedPipe) {
		return left, packed
	}
	return left, err
}

// pack writes the folder at root as a tar stream.
func pack(w io.Writer, root string) (left []string, err error) {
	out := tar.NewWriter(w)
	seen := map[[2]uint64]string{} // hard links: the first name of each file
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if walkErr != nil {
			if name == "." {
				return walkErr
			}
			left = append(left, name+": it cannot be read")
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			left = append(left, name+": it cannot be read")
			return nil
		}
		link, file := "", (*os.File)(nil)
		switch mode := info.Mode(); {
		case mode&fs.ModeSymlink != 0:
			if link, err = os.Readlink(path); err != nil {
				left = append(left, name+": the link cannot be read")
				return nil
			}
			target := link
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(path), target)
			}
			if rel, err := filepath.Rel(root, target); filepath.IsAbs(link) || err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
				left = append(left, name+": the link names "+link+", which is not brought by it")
			}
		case mode.IsRegular():
			if file, err = os.Open(path); err != nil {
				left = append(left, name+": it cannot be read")
				return nil
			}
			defer file.Close()
			if name == ".git" {
				left = append(left, ".git: it is a file, so the history is in another folder and did not come")
			}
		case !mode.IsDir():
			left = append(left, name+": a socket, a pipe or a device")
			return nil
		}
		header, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		header.Name, header.Format = name, tar.FormatPAX
		header.Uid, header.Gid, header.Uname, header.Gname = devID, devID, "", ""
		if stat, ok := info.Sys().(*syscall.Stat_t); ok && file != nil && stat.Nlink > 1 {
			key := [2]uint64{uint64(stat.Dev), stat.Ino}
			if first, ok := seen[key]; ok {
				header.Typeflag, header.Linkname, header.Size, file = tar.TypeLink, first, 0, nil
			} else {
				seen[key] = name
			}
		}
		if err := out.WriteHeader(header); err != nil {
			return err
		}
		if file == nil {
			return nil
		}
		// A file that changes while it is read keeps the size of its header.
		n, err := io.CopyN(out, file, header.Size)
		if n < header.Size {
			left = append(left, name+": it changed or failed while it was read")
			_, err = io.CopyN(out, zeros{}, header.Size-n)
		}
		return err
	})
	return left, errors.Join(err, out.Close())
}

const devID = 1000 // the uid and gid of dev in images/open/Dockerfile

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }
