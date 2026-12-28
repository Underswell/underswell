package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const usage = "usage: uw-vessel-job run -workspace ABSDIR [-sdkroot ABSDIR] [-step JSON] -- ABSPROG [ARG...] | reap (-grace DURATION | -kill)" + pinsUsage + sysvUsage + stageUsage

// reservedEnv names the variables the helper sets itself; a step's env may not replace them.
var reservedEnv = map[string]bool{
	"HOME": true, "TMPDIR": true, "CFFIXED_USER_HOME": true, "USER": true, "LOGNAME": true,
	"PATH": true, "SWIFTPM_MODULECACHE_OVERRIDE": true, "CLANG_MODULE_CACHE_PATH": true,
	"SDKROOT": true, "LANG": true, "UW_EXECUTION_ID": true,
}

type command struct {
	workspace   string
	sdkroot     string
	cwd         string
	path        string
	lang        string
	executionID string
	env         map[string]string
	argv        []string
	grace       time.Duration
	killOnly    bool
	pins        bool
	sysv        string
	stageDir    string
	account     string
}

func parse(args []string) (command, bool) {
	if len(args) == 0 {
		return command{}, false
	}
	switch args[0] {
	case "run":
		if len(args) < 5 || args[1] != "-workspace" || !filepath.IsAbs(args[2]) {
			return command{}, false
		}
		cmd := command{workspace: args[2]}
		args = args[3:]
		if args[0] == "-sdkroot" {
			if len(args) < 4 || !filepath.IsAbs(args[1]) {
				return command{}, false
			}
			cmd.sdkroot = args[1]
			args = args[2:]
		}
		if args[0] == "-step" {
			if len(args) < 4 || !decodeStepSettings(args[1], &cmd) {
				return command{}, false
			}
			args = args[2:]
		}
		if args[0] != "--" || !filepath.IsAbs(args[1]) {
			return command{}, false
		}
		cmd.argv = args[1:]
		return cmd, true
	case "pins":
		return command{pins: true}, pinsVerbOn && len(args) == 1
	case "stage":
		cmd, ok := parseStage(args)
		return cmd, ok && stageVerbOn
	case "sweep", "census":
		return command{sysv: args[0]}, sysvVerbOn && len(args) == 1
	case "reap":
		if len(args) == 2 && args[1] == "-kill" {
			return command{killOnly: true}, true
		}
		if len(args) == 3 && args[1] == "-grace" {
			grace, err := time.ParseDuration(args[2])
			return command{grace: grace}, err == nil && grace >= 0
		}
	}
	return command{}, false
}

func decodeStepSettings(settings string, cmd *command) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(settings), &fields) != nil {
		return false
	}
	for key, value := range fields {
		var err error
		switch key {
		case "cwd":
			err = json.Unmarshal(value, &cmd.cwd)
		case "path":
			err = json.Unmarshal(value, &cmd.path)
		case "lang":
			err = json.Unmarshal(value, &cmd.lang)
		case "execution_id":
			err = json.Unmarshal(value, &cmd.executionID)
		case "env":
			err = json.Unmarshal(value, &cmd.env)
		default:
			return false
		}
		if err != nil {
			return false
		}
	}
	if cmd.cwd != "" && !filepath.IsLocal(cmd.cwd) {
		return false
	}
	for key := range cmd.env {
		if key == "" || reservedEnv[key] || strings.ContainsAny(key, "=") {
			return false
		}
	}
	return true
}

func main() {
	cmd, ok := parse(os.Args[1:])
	if !ok {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	account, refusal := jobAccountFor(cmd)
	if refusal != "" {
		fmt.Fprintln(os.Stderr, refusal)
		os.Exit(3)
	}
	cmd.account = account
	if err := dispatch(cmd); err != nil {
		fmt.Fprintln(os.Stderr, "uw-vessel-job:", err)
		os.Exit(1)
	}
}

// dispatch runs the verb of a parsed command as the checked job account.
func dispatch(cmd command) error {
	var err error
	switch {
	case cmd.sysv == "sweep":
		err = sweepSysv(sysvHostOf())
	case cmd.sysv == "census":
		err = censusSysv(sysvHostOf(), os.Stdout)
	case cmd.pins:
		err = runPins(os.Stdout)
	case cmd.stageDir != "":
		err = stageExecution(cmd.stageDir, cmd.executionID)
	case cmd.workspace != "":
		err = run(cmd)
	default:
		err = reap(cmd)
	}
	return err
}
