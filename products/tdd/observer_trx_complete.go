package tdd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// trxComplete gives the one test assembly of a whole report, lower-cased: at least one definition, a result for every
// definition, one summary whose counters are the results' and whose outcome agrees with them.
func trxComplete(raw []byte) (string, error) {
	if err := trxPlain(raw); err != nil {
		return "", err
	}
	results, tests, err := trxRead(raw)
	if err != nil {
		return "", err
	}
	if err := trxStrict(raw); err != nil {
		return "", err
	}
	if len(tests) == 0 {
		return "", errors.New("the report defines no test")
	}
	output := ""
	for _, t := range tests {
		storage := strings.ToLower(t.storage)
		if output != "" && storage != output {
			return "", fmt.Errorf("the report names two test assemblies, %s and %s", output, storage)
		}
		output = storage
	}
	seen, count := map[string]bool{}, map[string]int{}
	for _, r := range results {
		if _, ok := tests[r.id]; !ok {
			return "", fmt.Errorf("the result %q has no definition", r.id)
		}
		seen[r.id] = true
		count[r.outcome]++
	}
	if len(seen) != len(tests) {
		return "", fmt.Errorf("%d of %d defined tests have a result", len(seen), len(tests))
	}
	return output, trxCounted(raw, len(results), count)
}

// trxCounted checks the summary of a report of n results, count of them by outcome. VSTest counts a skipped test in
// total only: notExecuted stays 0.
func trxCounted(raw []byte, n int, count map[string]int) error {
	outcome, got, ok := trxSummary(raw)
	if !ok {
		return errors.New("the report has not one summary with its counters")
	}
	passed, failed := count["Passed"], count["Failed"]
	want := map[string]int{"total": n, "passed": passed, "failed": failed, "executed": passed + failed}
	for name := range want {
		if _, ok := got[name]; !ok {
			return fmt.Errorf("the summary has no counter %s", name)
		}
	}
	for name, value := range got {
		if name == "notExecuted" && value == strconv.Itoa(count["NotExecuted"]) {
			continue
		}
		if value != strconv.Itoa(want[name]) {
			return fmt.Errorf("the summary counts %s %s, the results %d", name, value, want[name])
		}
	}
	says := "Completed"
	if failed > 0 {
		says = "Failed"
	}
	if outcome != says {
		return fmt.Errorf("the summary's outcome is %q, the results say %s", outcome, says)
	}
	return nil
}
