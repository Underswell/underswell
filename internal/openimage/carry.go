package openimage

// The data goes along to a new version: the paths that its project.json names in "data" are copied out of the
// former application's container into the new one, before anything runs there. The former one is only read.

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
)

// ownFiles are Underswell's in its folder of a container, and the secrets: never data.
var ownFiles = strings.Fields("ask.txt bin brought.git carried check.json in-repository log on project.json run.json said secrets talk.md")

// within: p is folder or lies in it.
func within(p, folder string) bool {
	return p == folder || strings.HasPrefix(p, strings.TrimSuffix(folder, "/")+"/")
}

// dataPaths are the paths of data as the container has them, and those that are refused.
func (d Docker) dataPaths(data []string) (paths, refused []string) {
	for _, named := range data {
		p := named
		if !path.IsAbs(p) {
			p = path.Join(d.dir(), p)
		}
		p = path.Clean(p)
		no := strings.ContainsAny(p, "\n\x00") || within(d.dir(), p) || within(d.state(), p) ||
			slices.ContainsFunc([]string{"/proc", "/sys", "/dev", "/run"}, func(f string) bool { return within(p, f) }) ||
			slices.ContainsFunc(ownFiles, func(f string) bool { return within(p, d.state()+"/"+f) })
		if no {
			refused = append(refused, named)
		} else {
			paths = append(paths, p)
		}
	}
	return paths, refused
}

var errNotThere = errors.New("not there")

// read hands what docker cp gives of the path p in the container, an archive, to take, with the kind of p.
// errNotThere: there is no such path. An archive that was not read to a good end is an error.
func (d Docker) read(ctx context.Context, container, p string, take func(kind byte, archive io.Reader) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var said bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", "cp", "-a", container+":"+p, "-")
	cmd.Env = append(os.Environ(), d.Env...)
	cmd.Stderr = &said
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return err
	}
	r := bufio.NewReaderSize(out, 16<<10)
	start, _ := r.Peek(16 << 10)
	head, bad := tar.NewReader(bytes.NewReader(start)).Next()
	if bad == nil {
		bad = take(head.Typeflag, r)
	}
	if bad != nil {
		cancel()
	}
	_, drained := io.Copy(io.Discard, r)
	err = cmd.Wait()
	switch text := said.String(); {
	case len(start) == 0 && err != nil && (strings.Contains(text, "Could not find the file") || strings.Contains(text, "No such container:path")):
		return errNotThere
	case len(start) == 0 || err != nil || drained != nil:
		return fmt.Errorf("%s could not be read out of its container: %w", p, errors.Join(bad, err, drained, errors.New(strings.TrimSpace(text))))
	}
	return bad
}

// has: the container has the path. What cannot be read counts as yes.
func (d Docker) has(ctx context.Context, container, p string) bool {
	err := d.read(ctx, container, p, func(byte, io.Reader) error { return errors.New("seen") })
	return !errors.Is(err, errNotThere)
}

var errRefused = errors.New("refused")

// copyPath puts from's p into to, in place of what to has there; with a file, the files that SQLite keeps beside
// it. Both are then read again and compared. links are where the copied links lead. What from has not is left as
// to has it: errNotThere. A path that is not its own real path in to: errRefused, and nothing is removed.
func (d Docker) copyPath(ctx context.Context, from, to, p string) (links []string, err error) {
	real, err := d.run(ctx, nil, "exec", "--user=0:0", to, "realpath", "-m", "--", p)
	if err != nil {
		return nil, err
	}
	if strings.TrimSuffix(real, "\n") != p {
		return nil, errRefused
	}
	beside := []string{p + "-wal", p + "-shm", p + "-journal"}
	one := func(p string, clear bool) error {
		return d.read(ctx, from, p, func(kind byte, archive io.Reader) error {
			if kind == tar.TypeSymlink {
				return fmt.Errorf("%s is a link, which is not copied", p)
			}
			if clear {
				gone := []string{p}
				if kind == tar.TypeReg {
					gone = append(gone, beside...)
				} else {
					beside = nil
				}
				if _, err := d.run(ctx, nil, append([]string{"exec", "--user=0:0", to, "rm", "-rf", "--"}, gone...)...); err != nil {
					return err
				}
				if _, err := d.run(ctx, nil, "exec", "--user=0:0", to, "mkdir", "-p", "--", path.Dir(p)); err != nil {
					return err
				}
			}
			_, err := d.run(ctx, archive, "cp", "-a", "-", to+":"+path.Dir(p))
			return err
		})
	}
	if err := one(p, true); err != nil {
		return nil, err
	}
	for _, p := range beside {
		if err := one(p, false); err != nil && !errors.Is(err, errNotThere) {
			return nil, err
		}
	}
	for _, p := range append([]string{p}, beside...) {
		was, out, err := d.inventory(ctx, from, p)
		if err != nil {
			return nil, err
		}
		is, _, err := d.inventory(ctx, to, p)
		if err != nil {
			return nil, err
		}
		if !maps.Equal(was, is) {
			return nil, fmt.Errorf("%s is not the same in the new version after the copy", p)
		}
		links = append(links, out...)
	}
	return links, nil
}

// inventory is what the container has at p, every entry by its name with kind, mode, size and content, and where
// the links in it lead. Nothing at p is an empty one.
func (d Docker) inventory(ctx context.Context, container, p string) (all map[string]string, links []string, err error) {
	all = map[string]string{}
	err = d.read(ctx, container, p, func(_ byte, archive io.Reader) error {
		for r := tar.NewReader(archive); ; {
			h, err := r.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			sum := sha256.New()
			if _, err := io.Copy(sum, r); err != nil {
				return err
			}
			all[path.Clean(h.Name)] = fmt.Sprintf("%c %o %d %x %s", h.Typeflag, h.Mode&0o7777, h.Size, sum.Sum(nil), h.Linkname)
			if h.Typeflag == tar.TypeSymlink {
				to := h.Linkname
				if !path.IsAbs(to) {
					to = path.Join(path.Dir(p), path.Dir(h.Name), to)
				}
				links = append(links, path.Clean(to))
			}
		}
	})
	if errors.Is(err, errNotThere) {
		err = nil
	}
	return all, links, err
}

// carry copies what the new version's commands name as data. whole: every named path went over, and every one
// that the former version named and has is among them. An error: the new container is not to be used.
func (d Docker) carry(ctx context.Context, from, to string, former, c Commands) (copied, notes []string, whole bool, err error) {
	paths, refused := d.dataPaths(c.Data)
	before, lost := d.dataPaths(former.Data)
	whole = len(refused) == 0 && len(lost) == 0
	for _, p := range refused {
		notes = append(notes, fmt.Sprintf("%q cannot be named as data: it was not copied", p))
	}
	for _, p := range lost {
		notes = append(notes, fmt.Sprintf("%q, data of the former version, cannot be named as data: it was not copied", p))
	}
	var links []string
	for _, p := range paths {
		out, e := d.copyPath(ctx, from, to, p)
		switch {
		case errors.Is(e, errNotThere):
			whole = false
			notes = append(notes, p+" is not in the former version: it is as the new version has it")
		case errors.Is(e, errRefused):
			whole = false
			notes = append(notes, p+" leads elsewhere in the new version: it was not copied")
		case e != nil:
			return nil, nil, false, e
		default:
			copied, links = append(copied, p), append(links, out...)
		}
	}
	for _, to := range links {
		if !slices.ContainsFunc(copied, func(p string) bool { return within(to, p) }) {
			whole = false
			notes = append(notes, "a link in your data leads to "+to+", which was not copied")
		}
	}
	for _, old := range before {
		if !slices.ContainsFunc(paths, func(p string) bool { return within(old, p) }) && d.has(ctx, from, old) {
			whole = false
			notes = append(notes, old+" held data of the former version, which the new one does not name: it was not copied")
		}
	}
	return copied, notes, whole && len(copied) > 0, nil
}

// fileOf is what a small file of a container holds, running or not; "" when it cannot be read.
func (d Docker) fileOf(ctx context.Context, id, file string) string {
	out, err := d.most(oneFile).run(ctx, nil, "cp", id+":"+file, "-")
	if err != nil {
		return ""
	}
	r := tar.NewReader(strings.NewReader(out))
	if _, err := r.Next(); err != nil {
		return ""
	}
	data, _ := io.ReadAll(r)
	return string(data)
}

// comesBack: of a new version with the former's data, a service or start fails that did not fail when the image
// was checked. A failed check does not count: it may count on sample data.
func comesBack(r Running) bool {
	return slices.ContainsFunc(r.Steps, func(o Outcome) bool {
		if o.Exit == 0 || strings.HasPrefix(o.Name, "check-") {
			return false
		}
		return r.Checked == nil || slices.ContainsFunc(r.Checked.Steps, func(was Outcome) bool { return was.Name == o.Name && was.Exit == 0 })
	})
}
