package tdd

import (
	"encoding/json"
	"fmt"
	"strconv"

	"underswell/internal/product"
	"underswell/internal/sandbox"
)

// The server's reading of one settled Swift test step. Nothing calls it yet.

// SwiftRemoteRun is what the server holds of the approved step 3: the stored events.jsonl and xunit.xml, its exit status and approved argv,
// the final commit, the measured environment digest of the run's pins (section 2.8), the profile's observer pin and the binding of the run.
type SwiftRemoteRun struct {
	Commit, EnvironmentDigest string
	Command                   []string
	Pin, Exit                 int
	Events, XUnit             []byte
	Bind                      SwiftBinding
}

// SwiftReading is the test result of the run and the go test -json stream it was read from, which the Red witness is collected from.
type SwiftReading struct {
	Output product.Output
	Stream []byte
}

// ReadSwiftRemote checks the stream (whole, bound) and the report (matched), writes the cases as a profile's go test -json stream and builds
// the result from it as the observer does, with the approved command, the exit status, the pin and the digest; the strict decoder reads it back.
func ReadSwiftRemote(in SwiftRemoteRun) (SwiftReading, error) {
	fail := func(err error) (SwiftReading, error) {
		return SwiftReading{}, fmt.Errorf("swift remote result: %w", err)
	}
	if len(in.Command) == 0 || in.Pin <= 0 || in.EnvironmentDigest == "" {
		return fail(fmt.Errorf("no approved command, observer pin or environment digest"))
	}
	run, err := ParseSwiftStream(in.Events)
	if err == nil {
		err = CheckSwiftWhole(in.Events, run, in.Exit)
	}
	if err == nil {
		err = BindSwiftStream(run, in.Bind)
	}
	var x SwiftXUnit
	if err == nil {
		x, err = ParseSwiftXUnit(in.XUnit)
	}
	if err == nil {
		err = MatchSwiftXUnit(run, x)
	}
	var files []VitestFile
	if err == nil {
		files, err = swiftFiles(run, in.Bind.Root)
	}
	if err != nil {
		return fail(err)
	}
	stream, _ := ProfileStream(files, 1)
	r, err := result(in.Commit, sandbox.ExecResult{Stdout: stream, StdoutTotal: int64(len(stream)), ExitCode: in.Exit})
	if err != nil {
		return fail(err)
	}
	r.Command, r.EnvironmentDigest = in.Command, in.EnvironmentDigest
	raw, err := r.payloadIn("")
	var m map[string]json.RawMessage
	if err == nil {
		err = json.Unmarshal(raw, &m)
	}
	if err == nil {
		m["observer_pin"] = json.RawMessage(strconv.Itoa(in.Pin))
		raw, err = json.Marshal(m)
	}
	if err == nil {
		_, err = Decode(raw)
	}
	if err != nil {
		return fail(err)
	}
	d, err := json.Marshal(detail{Stdout: untested(stream)})
	if err != nil {
		return fail(err)
	}
	return SwiftReading{Output: product.Output{Payload: raw, Detail: string(d)}, Stream: stream}, nil
}
