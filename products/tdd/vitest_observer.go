package tdd

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// VitestSystem is what the legacy uw-vitest-observer driver needs: run a command in a directory with its
// stdout and stderr going to stderr, read a file and remove one.
type VitestSystem interface {
	Run(dir string, argv []string, stderr io.Writer) (exitCode int, err error)
	ReadFile(path string) ([]byte, error)
	Remove(path string) error
}

// VitestHost is the real VitestSystem. A child killed by a signal has exit code -1.
type VitestHost struct{}

func (VitestHost) Run(dir string, argv []string, stderr io.Writer) (int, error) {
	if len(argv) == 0 {
		return 0, errors.New("no command to run")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, stderr, stderr
	var exit *exec.ExitError
	if err := cmd.Run(); errors.As(err, &exit) {
		return exit.ExitCode(), nil
	} else if err != nil {
		return 0, err
	}
	return 0, nil
}

func (VitestHost) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (VitestHost) Remove(path string) error { return os.Remove(path) }

// VitestObserverMain is the legacy driver of observer-angular, which the registered command no longer runs:
// "-C <dir> -- <child argv>", the child argv holding one --outputFile=<path> word. It writes the go test
// -json stream on stdout and returns the exit code. Its behavior is task the (open TDD). The driver runs
// Vitest and writes the stream. (checked)
func VitestObserverMain(args []string, sys VitestSystem, stdout, stderr io.Writer) int {
	dir := "uw-vitest-observer"
	fail := func(err error) int {
		stream, _ := VitestStream([]VitestFile{{Path: dir, Error: err.Error()}})
		_, _ = stdout.Write(stream)
		return 1
	}
	if len(args) < 2 || args[0] != "-C" || args[1] == "" {
		return fail(errors.New("expected -C and a non-empty directory"))
	}
	dir = args[1]
	if len(args) < 4 || args[2] != "--" || args[3] == "" {
		return fail(errors.New("expected -- followed by a child command"))
	}
	argv := args[3:]
	output := ""
	for _, arg := range argv {
		if arg == "--outputFile" {
			return fail(errors.New("expected --outputFile=<path> as one word"))
		}
		if strings.HasPrefix(arg, "--outputFile=") {
			if output != "" || arg == "--outputFile=" {
				return fail(errors.New("expected exactly one non-empty --outputFile=<path>"))
			}
			output = strings.TrimPrefix(arg, "--outputFile=")
		}
	}
	if output == "" {
		return fail(errors.New("expected exactly one non-empty --outputFile=<path>"))
	}
	if !filepath.IsAbs(output) {
		output = filepath.Join(dir, output)
	}
	if err := sys.Remove(output); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail(err)
	}
	exitCode, err := sys.Run(dir, argv, stderr)
	if err != nil {
		return fail(err)
	}
	report, err := sys.ReadFile(output)
	if err != nil {
		return fail(err)
	}
	files, err := ReadVitestReport(report, exitCode)
	if err != nil {
		return fail(err)
	}
	stream, failed := VitestStream(files)
	_, _ = stdout.Write(stream)
	if failed {
		return 1
	}
	return 0
}
