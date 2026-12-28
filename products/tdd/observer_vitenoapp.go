package tdd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"slices"
)

// The React observer's build step always runs; only its result is read. A build that ends by itself with code 1, in a
// run folder with no index.html, whose one error is Vite's "cannot resolve the entry module index.html", had no Vite
// application to build: the run records it as not checked. Every other failure stays a failure.

const viteProgram = "/node_modules/vite/bin/vite.js"

// viteSaidCap bounds the kept standard error of the build; more than this is no recognized form.
const viteSaidCap = 64 << 10

// viteBuild reads the build step of a run folder with no index.html; step is -1 when there is none to read.
type viteBuild struct {
	step int
	said bytes.Buffer
	over bool
}

// newViteBuild looks at the run folder of the observed tree; anything there named index.html, or a doubt, reads nothing.
func newViteBuild(a ObserverArgs, sys ObserverSystem) *viteBuild {
	b := &viteBuild{step: -1}
	l, ok := sys.(interface {
		Lstat(string) (os.FileInfo, error)
	})
	if a.Format != "vitest" || !ok {
		return b
	}
	if _, err := l.Lstat(path.Join(a.Dir, a.RunDir, "index.html")); !errors.Is(err, os.ErrNotExist) {
		return b
	}
	at := slices.IndexFunc(a.Steps, func(s ObserverStep) bool {
		return s.Name == "build" && len(s.Argv) > 2 && s.Argv[1] == viteProgram && s.Argv[2] == "build"
	})
	if at > a.Runner {
		b.step = at
	}
	return b
}

// tee keeps what step i writes to its standard error, when it is the build to read.
func (b *viteBuild) tee(i int, errOut io.Writer) io.Writer {
	if i != b.step {
		return errOut
	}
	return io.MultiWriter(errOut, b)
}

func (b *viteBuild) Write(p []byte) (int, error) {
	if b.over || b.said.Len()+len(p) > viteSaidCap {
		b.over = true
	} else {
		b.said.Write(p)
	}
	return len(p), nil
}

// waited forgives the build that succeeded and left a process holding its standard error: the pipe is the observer's own.
func (b *viteBuild) waited(i int, err error) error {
	if i == b.step && errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}

// unbuilt reports whether step i, ended with code, is the build that found no application.
func (b *viteBuild) unbuilt(i, code int) bool {
	return i == b.step && code == 1 && !b.over && viteNoEntry(b.said.String())
}

// Lstat is os.Lstat.
func (ObserverHost) Lstat(file string) (os.FileInfo, error) { return os.Lstat(file) }
