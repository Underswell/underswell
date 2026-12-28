package installcli

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"underswell/internal/sandbox"
)

// limitsRecord is the installation's limits in the state directory, no secret: one word of key=value pairs in
// limitKeys' order, the server's flags at the next start. No record: no flag, the server's defaults.
const limitsRecord = "limits"

// limitKeys are the record's keys, each with its server flag and today's value.
var limitKeys = []struct{ key, flag, value string }{
	{"cpus", "--sandbox-cpus", "2.0"}, {"memory", "--sandbox-memory", "2g"}, {"tmp", "--sandbox-tmp-size", "768m"},
	{"tool", "--tool-timeout", "0s"}, {"run", "--run-timeout", "15m"}, {"verify", "--verify-timeout", "15m"},
	{"turns", "--max-turns", "20"},
}

// maxTurns is the engine's cap on --max-turns (engine.MaxTurnsCap).
const maxTurns = 100

var limitsPattern = regexp.MustCompile("^[a-z]+=[0-9a-z.]+(,[a-z]+=[0-9a-z.]+)*$")

// parseLimits reads key=value pairs over today's values and gives the whole record, or the rule it breaks (the
// server's: sandbox.CheckLimits, run and verify of at least 15m and above tool, 1 to 100 turns), never a value.
func parseLimits(word string) (string, error) {
	values := map[string]string{}
	for _, k := range limitKeys {
		values[k.key] = k.value
	}
	if !limitsPattern.MatchString(word) {
		return "", errors.New("the limits are key=value pairs joined by commas, keys cpus, memory, tmp, tool, run, verify, turns")
	}
	seen := map[string]bool{}
	for _, pair := range strings.Split(word, ",") {
		k, v, _ := strings.Cut(pair, "=")
		if _, known := values[k]; !known || seen[k] {
			return "", errors.New("a limits key is unknown or repeated")
		}
		seen[k], values[k] = true, v
	}
	tool, err1 := time.ParseDuration(values["tool"])
	run, err2 := time.ParseDuration(values["run"])
	verify, err3 := time.ParseDuration(values["verify"])
	turns, err4 := strconv.Atoi(values["turns"])
	l := sandbox.Limits{CPUs: values["cpus"], Memory: values["memory"], TmpfsBytes: int(sandbox.SizeBytes(values["tmp"])), ToolTimeout: tool}
	switch {
	case err1 != nil || err2 != nil || err3 != nil:
		return "", errors.New("tool, run and verify are durations such as 30m")
	case sandbox.CheckLimits(l) != nil:
		return "", errors.New("cpus, memory, tmp and tool: " + sandbox.CheckLimits(l).Error())
	case run < 15*time.Minute || verify < 15*time.Minute:
		return "", errors.New("run and verify are at least 15m")
	case tool != 0 && (run <= tool || verify <= tool):
		return "", errors.New("run and verify are above tool")
	case err4 != nil || turns < 1 || turns > maxTurns:
		return "", errors.New("turns is a number from 1 to 100")
	}
	pairs := make([]string, len(limitKeys))
	for i, k := range limitKeys {
		pairs[i] = k.key + "=" + values[k.key]
	}
	return strings.Join(pairs, ","), nil
}
