// Command uw-open-judge judges one commit of an open project inside its container: it takes UW_OPEN_TEST
// (file::name), UW_OPEN_PHASE (red or green) and UW_OPEN_BASE (the commit before the change; absent in the
// verifier), writes one openresult.Result as JSON to standard output and its progress to standard error. It ends
// with zero whenever it wrote a result.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"underswell/internal/openimage"
	"underswell/internal/openjudge"
	"underswell/internal/openlay"
	"underswell/internal/openresult"
	"underswell/internal/redact"
)

func main() {
	// The engine runs it with a clean environment: the container's own comes back from its first process.
	data, _ := os.ReadFile("/proc/1/environ")
	for _, entry := range strings.Split(string(data), "\x00") {
		if k, v, ok := strings.Cut(entry, "="); ok && os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
	for k, v := range map[string]string{"HOME": "/root", "PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"} {
		if os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
	test, ok := openresult.Parse(os.Getenv("UW_OPEN_TEST"))
	phase := os.Getenv("UW_OPEN_PHASE")
	if !ok || (phase != "red" && phase != "green") {
		fmt.Fprintln(os.Stderr, "uw-open-judge: UW_OPEN_TEST must be file::name and UW_OPEN_PHASE red or green")
		os.Exit(2)
	}
	endAgentRuns()
	os.Setenv("UW_RUN", "judge") // so that the next run ends what this one leaves running
	j := fromEnvironment()
	j.Test, j.Phase = test, phase
	result, err := j.Run(context.Background())
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(result)
	}
	if err != nil {
		failed(err)
		os.Exit(1)
	}
}

// say writes a line of progress. The server keeps what is written here, so it goes through the filter by shape.
func say(line string) {
	kept, _ := redact.Text(line)
	fmt.Fprintln(os.Stderr, kept)
}

// failed says why no result was written: the reason can hold what a program printed.
func failed(err error) { say("uw-open-judge: " + err.Error()) }

// fromEnvironment is the judge of the container's own folders and variables.
func fromEnvironment() openjudge.Judge {
	return openjudge.Judge{Dirs: openlay.Dirs{Work: "/work", Project: "/project", State: "/uw"},
		Base: os.Getenv("UW_OPEN_BASE"), On: os.Getenv(openimage.OnVariable), Say: say}
}

// endAgentRuns ends what the agent's run tool left behind (openrun marks it), so that the services start afresh.
// Only in a container.
func endAgentRuns() {
	if _, err := os.Stat("/.dockerenv"); err != nil {
		return
	}
	all, _ := filepath.Glob("/proc/[0-9]*/environ")
	for _, path := range all {
		env, err := os.ReadFile(path)
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(path)))
		if err == nil && pid > 1 && pid != os.Getpid() && bytes.Contains(append([]byte{0}, env...), []byte("\x00UW_RUN=")) {
			syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}
