package tdd

import (
	"bufio"
	"bytes"
	"encoding/json"

	"underswell/internal/vessel/wire"
)

func exit(s wire.StepResult) int {
	if s.Exit == nil || s.NotRun {
		return -1
	}
	return *s.Exit
}

func stepError(r wire.Result, e string) bool {
	for _, s := range r.Steps {
		if s.Error == e {
			return true
		}
	}
	return false
}

// failedTest reports a go test -json event with Action fail that names a test.
func failedTest(stream []byte) bool {
	sc := bufio.NewScanner(bytes.NewReader(stream))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		var ev struct{ Action, Test string }
		if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.Action == "fail" && ev.Test != "" {
			return true
		}
	}
	return false
}
