package main

import (
	"net"
	"path/filepath"
)

// pinOps are the native operations the probes perform. The Darwin helper supplies the real ones
// (pins_darwin_ops.go); a check supplies fakes. Each returns the error of the operation itself.
type pinOps struct {
	dial   func(network, addr string) error
	open   func(path string) error
	create func(dir string) error
	shm    func(name string) error
	lookup func(name string) ([]string, error)
}

// The targets of the host-specific probes arrive in the step environment, set by the runner:
// the router address, the server address with its port, the other runner's data root and the DNS control name.
const (
	envRouter    = "UW_PINS_ROUTER"
	envServer    = "UW_PINS_SERVER"
	envOtherRoot = "UW_PINS_OTHER_ROOT"
	envDNSName   = "UW_PINS_DNS_NAME"
	noTarget     = "error no-target"
)

// runProbes performs every probe and returns the state of each, by key. A target the runner did not
// supply gives noTarget, which the server reads as a failed probe.
func runProbes(getenv func(string) string, ops pinOps) map[string]string {
	out := map[string]string{}
	tcp := func(key, host, port string) {
		if host == "" {
			out[key] = noTarget
			return
		}
		out[key] = probeState(ops.dial("tcp", net.JoinHostPort(host, port)))
	}
	tcp("probe_tcp_loopback_22", "127.0.0.1", "22")
	tcp("probe_tcp_router_53", getenv(envRouter), "53")
	out["probe_tcp_server"] = noTarget
	if server := getenv(envServer); server != "" {
		out["probe_tcp_server"] = probeState(ops.dial("tcp", server))
	}
	out["probe_udp_router_53"] = noTarget
	if router := getenv(envRouter); router != "" {
		out["probe_udp_router_53"] = probeState(ops.dial("udp", net.JoinHostPort(router, "53")))
	}
	out["probe_read_users_shared"] = probeState(ops.open("/Users/Shared"))
	out["probe_read_users_shared_data"] = probeState(ops.open("/System/Volumes/Data/Users/Shared"))
	out["probe_read_other_root"] = noTarget
	if root := getenv(envOtherRoot); filepath.IsAbs(root) {
		out["probe_read_other_root"] = probeState(ops.open(root))
	}
	out["probe_create_private_tmp"] = probeState(ops.create("/private/tmp"))
	out["probe_create_users_shared"] = probeState(ops.create("/Users/Shared"))
	out["probe_shm_create"] = probeState(ops.shm("/uw-pins-probe"))
	out["probe_dns_public_name"] = noTarget
	if name := getenv(envDNSName); name != "" {
		addrs, err := ops.lookup(name)
		out["probe_dns_public_name"] = lookupState(addrs, err)
	}
	return out
}
