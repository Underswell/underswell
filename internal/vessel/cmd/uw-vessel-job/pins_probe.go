package main

import (
	"errors"
	"fmt"
	"net"
	"syscall"
)

// pinProbeKeys are the native probes, in output order. Each value is "denied EPERM", "denied
// EACCES", "OPEN" (the operation worked), "error ..." (it failed for another reason, which proves
// nothing) or, for the lookup, "no-address" or "OPEN".
var pinProbeKeys = []string{
	"probe_tcp_loopback_22", "probe_tcp_router_53", "probe_tcp_server", "probe_udp_router_53",
	"probe_read_users_shared", "probe_read_users_shared_data", "probe_read_other_root",
	"probe_create_private_tmp", "probe_create_users_shared", "probe_shm_create", "probe_dns_public_name",
}

// probeState classifies the error of one native operation. Denied means EPERM or EACCES and nothing else.
func probeState(err error) string {
	var errno syscall.Errno
	switch {
	case err == nil:
		return "OPEN"
	case errors.Is(err, syscall.EPERM):
		return "denied EPERM"
	case errors.Is(err, syscall.EACCES):
		return "denied EACCES"
	case errors.As(err, &errno):
		return fmt.Sprintf("error errno %d", int(errno))
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return "error timeout"
	}
	return "error failed"
}

// lookupState: a lookup that returns no address (or fails) is "no-address"; the lookup alone cannot
// say why it failed. Any address, even beside an error, means the lookup was open.
func lookupState(addrs []string, _ error) string {
	if len(addrs) == 0 {
		return "no-address"
	}
	return "OPEN"
}
