package tdd

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// checkRunner finds the runner step and checks the report options against the format, and the report against the
// runner's own output word: Vitest --outputFile=<report>, pytest --junitxml=<report>, TRX --results-directory <dir>
// with the logger word trx;LogFileName=<base>, or with --reports-glob the word trx;LogFilePrefix=<prefix>
// (checkTRXReports). Surefire reads --reports-glob only (Maven cannot move its reports from the command line); libtest
// reads the build step's stdout, so it takes neither option.
func (a *ObserverArgs) checkRunner() error {
	runner := "test"
	if a.Format == "libtest" {
		runner = "build"
	}
	a.Runner = slices.IndexFunc(a.Steps, func(s ObserverStep) bool { return s.Name == runner })
	if a.Runner < 0 {
		return fmt.Errorf("no %s step: the %s runner", runner, a.Format)
	}
	switch a.Format {
	case "gotest":
		if a.Report != "" || a.ReportsGlob != "" || a.Runner != len(a.Steps)-1 {
			return errors.New("gotest passes the test step's stdout on: no --report or --reports-glob, and no step after it")
		}
		return nil
	case "libtest":
		if a.Report != "" || a.ReportsGlob != "" {
			return errors.New("libtest reads the build step's stdout: no --report or --reports-glob")
		}
		return nil
	case "surefire-java", "surefire-kotlin":
		if a.Report != "" || a.ReportsGlob == "" {
			return fmt.Errorf("%s reads --reports-glob only", a.Format)
		}
		return nil
	case "trx":
		if a.ReportsGlob != "" {
			return a.checkTRXReports()
		}
	}
	if a.Report == "" || a.ReportsGlob != "" {
		return fmt.Errorf("%s reads --report only", a.Format)
	}
	argv := a.Steps[a.Runner].Argv
	dir, base := path.Split(a.Report)
	ok := false
	switch a.Format {
	case "vitest":
		ok = slices.Contains(argv, "--outputFile="+a.Report)
	case "pytest":
		ok = slices.Contains(argv, "--junitxml="+a.Report)
	case "trx":
		k := slices.Index(argv, "--results-directory")
		ok = k >= 0 && k+1 < len(argv) && argv[k+1]+"/" == dir && slices.Contains(argv, "trx;LogFileName="+base)
	}
	if !ok {
		return fmt.Errorf("the %s runner's own output word does not name the report %s", a.Format, a.Report)
	}
	return nil
}

// trxPrefix is a logger prefix that is no pattern.
var trxPrefix = regexp.MustCompile("^[A-Za-z0-9_-]+$")

// trxDirectory reports whether p, cleaned, is a directory other than the root or ".", written with no "." or ".." word.
func trxDirectory(p string) bool {
	words := strings.Split(p, "/")
	return path.Clean(p) != "/" && path.Clean(p) != "." && !slices.Contains(words, ".") && !slices.Contains(words, "..")
}

// checkTRXReports: the TRX logger names its reports <prefix>_<target>_<time>.trx in --results-directory, so the pattern
// is <results directory>/<prefix>_*.trx and one run writes one report per test assembly and target.
func (a *ObserverArgs) checkTRXReports() error {
	argv := a.Steps[a.Runner].Argv
	dir, base := path.Split(a.ReportsGlob)
	prefix, ok := strings.CutSuffix(base, "_*.trx")
	k := slices.Index(argv, "--results-directory")
	if a.Report != "" || !ok || !trxPrefix.MatchString(prefix) || k < 0 || k+1 >= len(argv) ||
		!trxDirectory(dir) || !trxDirectory(argv[k+1]) || path.Clean(argv[k+1]) != path.Clean(dir) || !slices.Contains(argv, "trx;LogFilePrefix="+prefix) {
		return fmt.Errorf("the trx runner's own output word does not name the reports %s", a.ReportsGlob)
	}
	return nil
}
