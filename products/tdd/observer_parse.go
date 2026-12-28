package tdd

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// ParseObserverArgs reads the driver's arguments; any error is a usage error, a package error with no test.
func ParseObserverArgs(args []string) (ObserverArgs, error) {
	var a ObserverArgs
	for _, w := range args {
		if w == "" || strings.IndexFunc(w, unicode.IsSpace) >= 0 {
			return a, fmt.Errorf("the word %q is empty or holds whitespace", w)
		}
	}
	if len(args) < 3 || !slices.Contains(observerFormats, args[0]) || args[1] != "-C" {
		return a, errors.New("expected <format> -C <dir>, with a format among " + strings.Join(observerFormats, " "))
	}
	a.Format, a.Dir = args[0], args[2]
	i := 3
	for ; i < len(args) && !strings.HasPrefix(args[i], "--step="); i++ {
		key, value, _ := strings.Cut(args[i], "=")
		switch {
		case key == "--copy-to" && a.CopyTo == "" && observerAbsolute(value) && strings.HasPrefix(value, "/tmp/"):
			a.CopyTo = value
		case key == "--report" && a.Report == "" && observerAbsolute(value):
			a.Report = value
		case key == "--run-dir" && a.RunDir == "" && !a.NodeRun && a.Format == "vitest" && value == "@node":
			a.NodeRun = true
		case key == "--run-dir" && a.RunDir == "" && !a.NodeRun && a.Format == "vitest" && strings.HasPrefix(value, "@node,") && observerRelative(value[len("@node,"):]):
			a.NodeRun, a.RunDir = true, value[len("@node,"):]
		case key == "--run-dir" && a.RunDir == "" && !a.NodeRun && observerRelative(value) && !strings.HasPrefix(value, "@"):
			a.RunDir = value
		case key == "--reports-glob" && a.ReportsGlob == "" && observerReportGlob(a.Format, value):
			a.ReportsGlob = value
		case key == "--run-env" && a.Format == "libtest":
			k, v, ok := strings.Cut(value, "=")
			if !ok || !observerWord(k, true) || v == "" {
				return a, fmt.Errorf("expected --run-env=<KEY>=<value>, got %q", args[i])
			}
			a.RunEnv = append(a.RunEnv, value)
		default:
			return a, fmt.Errorf("unexpected or repeated option %q", args[i])
		}
	}
	for i < len(args) {
		if strings.HasPrefix(args[i], "--step-ng=") && len(a.Steps) > 0 {
			if err := a.parseNg(args[i:]); err != nil {
				return a, err
			}
			break
		}
		name, count, _ := strings.Cut(strings.TrimPrefix(args[i], "--step="), ":")
		n, err := strconv.Atoi(count)
		if !strings.HasPrefix(args[i], "--step=") || !observerWord(name, false) || err != nil || n < 1 || strconv.Itoa(n) != count || i+n >= len(args) {
			return a, fmt.Errorf("expected --step=<name>:<n> and n words, got %q", args[i])
		}
		if slices.ContainsFunc(a.Steps, func(s ObserverStep) bool { return s.Name == name }) || !strings.HasPrefix(args[i+1], "/") {
			return a, fmt.Errorf("step %s is repeated or does not start with an absolute program path", name)
		}
		a.Steps = append(a.Steps, ObserverStep{Name: name, Argv: slices.Clone(args[i+1 : i+1+n])})
		i += 1 + n
	}
	return a, a.checkRunner()
}

// observerReportGlob is --reports-glob of a format: for TRX an absolute pattern, outside the tree; else a relative one.
func observerReportGlob(format, p string) bool {
	if format == "trx" {
		rest, ok := strings.CutPrefix(p, "/")
		return ok && observerGlob(rest) && strings.Contains(rest, "/")
	}
	return observerGlob(p)
}

// observerGlob reports whether p is a relative report pattern: clean directories not above the tree, then a base name
// holding the one "*".
func observerGlob(p string) bool {
	dir, base := path.Split(p)
	_, err := path.Match(base, "")
	return err == nil && strings.Count(p, "*") == 1 && strings.Contains(base, "*") && !strings.HasPrefix(p, "/") &&
		(dir == "" || path.Clean(dir)+"/" == dir && !strings.HasPrefix(dir, "../"))
}
