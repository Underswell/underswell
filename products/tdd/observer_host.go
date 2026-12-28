package tdd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ObserverHost is the real ObserverSystem. A child killed by a signal has exit code -1. A child whose output pipe a
// process it left behind still holds after it exits did not run, once observerWaitDelay has passed.
type ObserverHost struct{}

var observerWaitDelay = 10 * time.Second

func (ObserverHost) Run(dir string, argv []string, stdout, stderr io.Writer) (int, error) {
	if len(argv) == 0 {
		return 0, errors.New("no command to run")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = dir, stdout, stderr, observerWaitDelay
	var exit *exec.ExitError
	if err := cmd.Run(); errors.As(err, &exit) {
		return exit.ExitCode(), nil
	} else if err != nil {
		return 0, err
	}
	return 0, nil
}

func (ObserverHost) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (ObserverHost) Remove(path string) error { return os.Remove(path) }

func (ObserverHost) MkdirAll(path string) error { return os.MkdirAll(path, 0o755) }

func (ObserverHost) WriteFile(path string, data []byte) error { return os.WriteFile(path, data, 0o644) }

func (ObserverHost) Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

var observerWalk = filepath.WalkDir

// Files lists the tree's files and symbolic links, relative and "/"-separated, in lexical order, with every .git left out.
// It answers fs.ErrNotExist only when dir itself is not there: what fails during the walk is another error.
func (ObserverHost) Files(dir string) ([]string, error) {
	if _, err := os.Lstat(dir); err != nil {
		return nil, err
	}
	var files []string
	err := observerWalk(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("listing %s: %v", dir, err)
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() && d.Name() != ".git" {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files, err
}
