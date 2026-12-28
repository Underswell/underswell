package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"underswell/internal/prep"
)

// The probe mode of uw-prep: uw-prep with the one argument --probe reads one prep.ProbeRequest on its standard input,
// fetches its URL through the deps proxy, and prints one prep.ProbeResult. It is entered from this file's init, so that
// main.go does not change: a second mode of the command (a fetch) adds its own file the same way.

// probeFlag is the one argument of the probe mode.
const probeFlag = "--probe"

func init() {
	if probeRequested(os.Args[1:]) {
		os.Exit(runProbe(os.Stdin, os.Stdout, os.Stderr, "/tmp/uw"))
	}
}

// probeRequested is true for the probe mode's one argument and nothing else, so that no input directory is mistaken
// for it (a preparation's argument is an absolute path).
func probeRequested(args []string) bool { return len(args) == 1 && args[0] == probeFlag }

// runProbe is the probe mode with its streams and its root given. The answer is the closed result alone; every other
// outcome is a fixed line on stderr and exit 2 (a request that is not usable names no value).
func runProbe(stdin io.Reader, stdout, stderr io.Writer, root string) int {
	raw, err := io.ReadAll(io.LimitReader(stdin, 128<<10+1))
	if err == nil && len(raw) > 128<<10 {
		err = errors.New("the request is larger than 128 KiB")
	}
	var q prep.ProbeRequest
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&q); err == nil {
			err = q.Check()
		}
	}
	clear(raw)
	if err != nil {
		fmt.Fprintln(stderr, "uw-prep: the probe request is not usable")
		return 2
	}
	out, _ := json.Marshal(prep.Probe(context.Background(), q, root))
	fmt.Fprintln(stdout, string(out))
	return 0
}
