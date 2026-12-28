package sourcedriver

import (
	"bytes"
	"fmt"
	"strings"
)

// bigChild is a Git child whose stdout may hold up to limit bytes.
func (d *driver) bigChild(step string, argv []string, limit int) *child {
	c := d.child(step, argv)
	c.stdout = &bounded{cap: limit}
	c.cmd.Stdout = c.stdout
	return c
}

// outcome is finish with a stdout past its bound told apart from a diagnostics stream past its own.
func (d *driver) outcome(c *child) (int, TargetRead) {
	exit, r := d.finish(c, c.cmd.Run())
	if r.Code == CodeDiagnosticsTruncated && c.stdout.truncated() {
		r.Code = CodeTreeTooLarge
	}
	return exit, r
}

func (d *driver) treeList(repo func(...string) []string, base string, w *bytes.Buffer) TargetRead {
	c := d.bigChild("list the tree", repo("ls-tree", "-r", "-z", "--full-tree", base), TreeListCap)
	exit, r := d.outcome(c)
	switch {
	case r.Code != "":
		return r
	case exit != 0:
		return readFailure(c.step, CodeFailed)
	}
	for _, rec := range strings.Split(string(c.stdout.buf), string(rune(0))) {
		meta, path, ok := strings.Cut(rec, string(rune(9)))
		f := strings.Fields(meta)
		if ok && len(f) == 3 && f[1] == "blob" && (f[0] == "100644" || f[0] == "100755") && ValidTreePath(path) {
			fmt.Fprintf(w, "%s %s %s"+string(rune(10)), f[0], f[2], path)
		}
	}
	return TargetRead{}
}

func (d *driver) treeRead(repo func(...string) []string, a TreeArgs, w *bytes.Buffer) TargetRead {
	for _, p := range a.Paths {
		c := d.bigChild("read a file", repo("cat-file", "blob", a.Base+":"+p), MaxTreeBlob)
		exit, r := d.outcome(c)
		if r.Code != "" {
			return r
		}
		if exit != 0 { // not a file of the commit: left out
			continue
		}
		fmt.Fprintf(w, "blob %d %s"+string(rune(10)), len(c.stdout.buf), p)
		w.Write(c.stdout.buf)
		w.WriteByte(10)
		if w.Len() > TreeReadCap {
			return readFailure(c.step, CodeTreeTooLarge)
		}
	}
	return TargetRead{}
}
