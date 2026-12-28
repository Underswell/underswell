package executor

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// sysvLF is the line break of the helper's census.
const sysvLF = string(rune(10))

const sysvMaxOutput = 64 << 10

// parseSysvCensus reads the helper's census: one "m ID", "s ID" or "q ID" line per object the job
// account still holds, nothing else. Any other line makes the census unconfirmed.
func parseSysvCensus(out []byte) ([]string, error) {
	if len(out) > sysvMaxOutput {
		return nil, errors.New("system V census output is too large")
	}
	if len(out) == 0 {
		return nil, nil
	}
	var held []string
	for _, line := range strings.Split(strings.TrimSuffix(string(out), sysvLF), sysvLF) {
		kind, id, ok := strings.Cut(line, " ")
		number, err := strconv.Atoi(id)
		if !ok || len(kind) != 1 || !strings.Contains("msq", kind) || err != nil || number < 0 || id != strconv.Itoa(number) {
			return nil, fmt.Errorf("system V census line %q is not a kind and an ID", line)
		}
		held = append(held, line)
	}
	return held, nil
}
