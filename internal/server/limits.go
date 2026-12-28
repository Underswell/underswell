package server

import (
	"errors"
	"net"
	"strconv"
	"time"

	"underswell/internal/engine"
	"underswell/internal/sandbox"
)

// limitFlags are the limit flags as given.
type limitFlags struct{ cpus, memory, tmpSize, toolTimeout, runTimeout, verifyTimeout *string }

// setLimits checks the limit flags by the sandbox's rule, with run and verify timeouts of at least 15 minutes and
// above a floor; Options keep zero for today's. An error never quotes a value.
func (o *Options) setLimits(f limitFlags) error {
	tool, err1 := time.ParseDuration(*f.toolTimeout)
	run, err2 := time.ParseDuration(*f.runTimeout)
	verify, err3 := time.ParseDuration(*f.verifyTimeout)
	l := sandbox.Limits{CPUs: *f.cpus, Memory: *f.memory, TmpfsBytes: int(sandbox.SizeBytes(*f.tmpSize)), ToolTimeout: tool}
	switch {
	case err1 != nil || err2 != nil || err3 != nil:
		return errors.New("--tool-timeout, --run-timeout and --verify-timeout must be durations such as 30m")
	case sandbox.CheckLimits(l) != nil:
		return errors.New("--sandbox-cpus, --sandbox-memory, --sandbox-tmp-size and --tool-timeout: " + limitRule)
	case run < engine.DefaultRunTimeout || verify < engine.DefaultVerifyTimeout:
		return errors.New("--run-timeout and --verify-timeout must be at least 15m")
	case tool != 0 && (run <= tool || verify <= tool):
		return errors.New("--run-timeout and --verify-timeout must be above --tool-timeout")
	}
	if l != sandbox.DefaultLimits() {
		o.Limits = l
	}
	if run != engine.DefaultRunTimeout {
		o.RunTimeout = run
	}
	if verify != engine.DefaultVerifyTimeout {
		o.VerifyTimeout = verify
	}
	return nil
}

const limitRule = "none below 2.0, 2g, 768m; /tmp and data tmpfs under the memory; a floor 0s or above 600s"

// swiftFlags are the two remote verify bound flags as given, and whether each was given at all: a flag that is present with an
// empty value is refused, never taken for an absent one.
type swiftFlags struct {
	limit, queue           *string
	limitGiven, queueGiven bool
}

const (
	defaultRemoteVerifyLimit = 25 * time.Minute // from assignment to settlement
	remoteQueueMargin        = 5 * time.Minute  // the default queue is (slots - 1) times the limit plus this
	remoteQueueFloor         = 2 * time.Minute  // the least the queue may be above (slots - 1) times the limit
	remoteVerifyHeadroom     = 10 * time.Minute // --verify-timeout is at least the queue plus the limit plus this
	remoteBoundCeiling       = 24 * time.Hour   // a bound above a day is a typing mistake, and keeps the sums far from overflow
)

// setSwift checks --enable-swift and its bounds. A bound flag present with an empty value is refused, off or on. Off,
// the default, changes nothing and the two bound flags are refused; on, the bounds are positive, the queue leaves room
// for the other slots, --verify-timeout covers queue, limit and ten minutes (40m with one slot and the defaults, 65m
// with two), and the runner listener is on its own loopback address. An error never quotes a value.
func (o *Options) setSwift(f swiftFlags) error {
	if (f.limitGiven && *f.limit == "") || (f.queueGiven && *f.queue == "") {
		return errors.New("--remote-verify-limit and --remote-verify-queue must not be empty")
	}
	if !o.EnableSwift {
		if f.limitGiven || f.queueGiven {
			return errors.New("--remote-verify-limit and --remote-verify-queue need --enable-swift")
		}
		return nil
	}
	limit, err1 := durationOr(f.limitGiven, *f.limit, defaultRemoteVerifyLimit)
	queue, err2 := durationOr(f.queueGiven, *f.queue, time.Duration(o.Slots-1)*limit+remoteQueueMargin)
	verify := o.VerifyTimeout
	if verify == 0 {
		verify = engine.DefaultVerifyTimeout
	}
	switch {
	case err1 != nil || err2 != nil:
		return errors.New("--remote-verify-limit and --remote-verify-queue must be durations such as 25m")
	case limit <= 0 || queue <= 0 || limit > remoteBoundCeiling || queue > remoteBoundCeiling:
		return errors.New("--remote-verify-limit and --remote-verify-queue must be positive and at most 24h")
	case queue < time.Duration(o.Slots-1)*limit+remoteQueueFloor:
		return errors.New("--remote-verify-queue must be at least --slots minus one times --remote-verify-limit plus 2m")
	case verify < queue+limit+remoteVerifyHeadroom:
		return errors.New("--verify-timeout must be at least --remote-verify-queue plus --remote-verify-limit plus 10m")
	}
	if err := checkSwiftListener(o.Listen, o.VesselListen); err != nil {
		return err
	}
	o.RemoteVerifyLimit, o.RemoteVerifyQueue = limit, queue
	return nil
}

// durationOr is the duration in s when the flag was given, else def.
func durationOr(given bool, s string, def time.Duration) (time.Duration, error) {
	if !given {
		return def, nil
	}
	return time.ParseDuration(s)
}

// portNumber is the TCP port in the digits of s, 1 to 65535; leading zeros are the same port.
func portNumber(s string) (int, bool) {
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1 && n <= 65535
}

// checkSwiftListener requires, with Swift on, both listener ports as decimal numbers from 1 to 65535 (no service name, no lookup), the
// runner listener at a literal loopback address, and the two ports different as numbers, so 07421 is 7421; an API address that
// cannot be read is refused. An error never quotes a value.
func checkSwiftListener(api, vessel string) error {
	host, port, _ := net.SplitHostPort(vessel)
	n, ok := portNumber(port)
	_, apiPort, _ := net.SplitHostPort(api)
	m, apiOK := portNumber(apiPort)
	switch {
	case vessel == "":
		return errors.New("--enable-swift needs --vessel-listen")
	case net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() || !ok:
		return errors.New("--vessel-listen must be a literal loopback address with a decimal port when --enable-swift is on")
	case !apiOK:
		return errors.New("--listen must be an address with a decimal port from 1 to 65535 when --enable-swift is on")
	case m == n:
		return errors.New("--vessel-listen must differ from --listen in port when --enable-swift is on")
	}
	return nil
}
