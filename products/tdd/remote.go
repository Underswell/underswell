package tdd

import (
	"strings"

	"underswell/internal/product"
	"underswell/internal/textenv"
	"underswell/internal/vessel/wire"
)

// Remote is the TDD product's remote job: go build ./..., then go test -json ./... with its stdout
// in the required artifact test.json, offline and with the runner's own toolchain, on linux/amd64
// with go; and its reading of a settled result.
func Remote() *product.Remote { return &product.Remote{Job: remoteJob, Read: readRemote} }

func remoteJob() product.RemoteJob {
	env := map[string]string{"GOTOOLCHAIN": "local", "GOFLAGS": "-mod=readonly", "GOPROXY": "off"}
	for _, entry := range textenv.Vars() { // the character type of the local runs
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
	}
	return product.RemoteJob{
		Requirements: wire.Requirements{OS: "linux", Arch: "amd64", Tools: []string{"go"}},
		Steps: []wire.Step{{Argv: []string{"go", "build", "./..."}, Env: env},
			{Argv: []string{"go", "test", "-json", "./..."}, Env: env, StdoutArtifact: "test.json"}},
		ExpectedArtifacts: []wire.Expected{{Path: "test.json", Required: true}},
		TimeoutSeconds:    1800,
	}
}

// The readings of a remote TDD result.
const (
	RemotePass        = "pass"
	RemoteTestsFailed = "tests failed"
	RemoteBuildError  = "build error"
	RemoteToolMissing = "tool missing"
	RemoteCancelled   = "cancelled"
	RemoteIncomplete  = "incomplete"
)

// readRemote reads a settled result; a test that failed in test.json is "tests failed", a nonzero
// exit without one is "build error". The reading is never a verdict: it carries the remote label.
func readRemote(outcome, reason string, complete bool, sealed []byte, artifacts map[string][]byte) product.RemoteReading {
	r := product.RemoteReading{Reading: RemoteIncomplete, Detail: outcome, Trust: wire.RemoteEvidenceLabel + "; " + wire.SideEffectsStatement}
	var res wire.Result
	_ = wire.Decode(sealed, &res)
	switch {
	case outcome == wire.Cancelled || outcome == wire.Withdrawn:
		r.Reading = RemoteCancelled
	case reason == wire.ReasonToolMissing || stepError(res, wire.ErrorToolMissing):
		r.Reading = RemoteToolMissing
	case outcome != wire.Completed || len(res.Steps) != 2 || !complete:
		r.Detail = outcome + " " + reason
	case exit(res.Steps[0]) != 0:
		r.Reading = RemoteBuildError
	case exit(res.Steps[1]) == 0:
		r.Reading = RemotePass
	case failedTest(artifacts["test.json"]):
		r.Reading = RemoteTestsFailed
	default:
		r.Reading = RemoteBuildError
	}
	return r
}
