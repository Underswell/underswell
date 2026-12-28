package tdd

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// observerTRXReports reads every report the absolute --reports-glob matches, one per test assembly and target, and merges
// them. A report counts only if it is whole and of an expected output (r.Expected, fixed between build and test), once;
// every expected output needs its report.
func observerTRXReports(a ObserverArgs, sys ObserverSystem, r observerReport) ([]VitestFile, error) {
	names, err := observerReportNames(a, sys)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no report matches %s", a.ReportsGlob)
	}
	byOutput := map[string][]VitestFile{}
	for _, name := range names {
		raw, err := sys.ReadFile(name)
		if err != nil {
			return nil, err
		}
		output, err := trxComplete(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", name, err)
		}
		if _, ok := byOutput[output]; ok {
			return nil, fmt.Errorf("two reports are for %s", output)
		}
		project, ok := r.Expected[output]
		if !ok {
			return nil, fmt.Errorf("%s is for %s, which the build did not write as a test output (%s)", name, output, trxMatches(r.Tree, output))
		}
		if byOutput[output], err = TRXFiles(raw, []string{project}); err != nil {
			return nil, fmt.Errorf("%s: %v", name, err)
		}
	}
	targets := map[string]int{}
	for _, project := range r.Expected {
		targets[project]++
	}
	var files []VitestFile
	texted := map[string]bool{}
	for _, output := range slices.Sorted(maps.Keys(r.Expected)) {
		one, ok := byOutput[output]
		if !ok {
			return nil, fmt.Errorf("no report for the test assembly %s", output)
		}
		trxTexted(one, texted)
		if targets[r.Expected[output]] > 1 {
			trxLabel(one, strings.TrimPrefix(path.Dir(output), strings.ToLower(r.Root)+"/"))
		}
		files = trxMerge(files, one)
	}
	trxUnlabel(files, texted)
	return files, nil
}

// trxMatches says how many test projects of the tree have the assembly name of output.
func trxMatches(tree []string, output string) string {
	assembly := strings.TrimSuffix(path.Base(output), ".dll")
	_, named, _ := observerNamed(tree)
	_, n := observerMatches(named, assembly)
	return fmt.Sprintf("the test assembly %s matches %d test projects", assembly, n)
}
