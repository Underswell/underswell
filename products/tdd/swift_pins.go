package tdd

import (
	"fmt"
	"strings"
)

// The server's reading of the pins that the helper's fixed pins verb prints before any candidate code runs. Four
// ordered groups of unique "key value" lines, under 4 KiB, whole. The key lists are those of the helper
// (internal/vessel/cmd/uw-vessel-job/pins.go). Nothing calls this yet.

// swiftPinsMax bounds the head: the helper refuses an output of this many bytes or more.
const swiftPinsMax = 4096

// swiftPinGroups are the four groups in output order: per run, measured, checked, probes.
var swiftPinGroups = [][]string{
	{"execution_id", "workspace", "user", "uid"},
	{
		"runner_sha256", "helper_sha256", "profile_sha256", "product_version", "product_build_version",
		"uname_release", "uname_machine", "sip_status", "swift_version", "swift_frontend_sha256",
		"swift_package_sha256", "swift_driver_sha256", "clang_sha256", "testing_libraries_sha256",
		"clt_ld_sha256", "sdk_settings_sha256", "toolchain_manifest_sha256", "sdk_manifest_sha256",
		"clt_bin_manifest_sha256",
	},
	{"toolchain_path", "sdk_name"},
	{
		"probe_tcp_loopback_22", "probe_tcp_router_53", "probe_tcp_server", "probe_udp_router_53",
		"probe_read_users_shared", "probe_read_users_shared_data", "probe_read_other_root",
		"probe_create_private_tmp", "probe_create_users_shared", "probe_shm_create", "probe_dns_public_name",
	},
}

// SwiftPins is one run's pins. Measured holds the group-two lines whole ("key value", no line feed) in output order, which is what the
// environment digest covers; the per-run values and the probes never enter it.
type SwiftPins struct {
	ExecutionID, Workspace, User, UID string
	Measured                          []string
	ToolchainPath, SDKName            string
	Probes                            map[string]string
}

// ParseSwiftPins reads the stored stdout head of step 1. It refuses a head of 4096 bytes or more, one that does not end with a line feed
// or holds a byte outside printable ASCII, a line that is not "key value", and any key that is missing, repeated, unknown or out of place.
func ParseSwiftPins(head []byte) (SwiftPins, error) {
	fail := func(format string, a ...any) (SwiftPins, error) {
		return SwiftPins{}, fmt.Errorf("swift pins: "+format, a...)
	}
	var keys []string
	group := map[string]int{}
	for g, ks := range swiftPinGroups {
		for _, k := range ks {
			keys, group[k] = append(keys, k), g+1
		}
	}
	switch {
	case len(head) >= swiftPinsMax:
		return fail("%d bytes, the head must be under %d", len(head), swiftPinsMax)
	case !strings.HasSuffix(string(head), swiftNL):
		return fail("the head does not end with a line feed (truncated)")
	}
	for _, c := range head {
		if c != 10 && (c < 32 || c > 126) {
			return fail("the head holds the byte %d", c)
		}
	}
	vals := map[string]string{}
	lines := strings.Split(strings.TrimSuffix(string(head), swiftNL), swiftNL)
	for i, line := range lines {
		key, val, _ := strings.Cut(line, " ") // a line with no space has no value, which is refused below
		switch _, seen := vals[key]; {
		case val == "" || strings.TrimSpace(val) != val:
			return fail("line %d is not a key and a value", i+1)
		case i < len(keys) && key == keys[i]:
		case seen:
			return fail("line %d repeats the key %s", i+1, key)
		case group[key] == 0:
			return fail("line %d has the unknown key %s", i+1, key)
		default:
			return fail("line %d has %s of group %d, out of its place or group", i+1, key, group[key])
		}
		vals[key] = val
	}
	if len(lines) < len(keys) { // a longer head never gets here: a line past the last key is repeated, unknown or out of place
		return fail("%d lines, want %d", len(lines), len(keys))
	}
	p := SwiftPins{ExecutionID: vals["execution_id"], Workspace: vals["workspace"], User: vals["user"], UID: vals["uid"],
		ToolchainPath: vals["toolchain_path"], SDKName: vals["sdk_name"], Probes: map[string]string{}}
	for _, k := range swiftPinGroups[1] {
		p.Measured = append(p.Measured, k+" "+vals[k])
	}
	for _, k := range swiftPinGroups[3] {
		p.Probes[k] = vals[k]
	}
	return p, nil
}

// Denied requires every native probe to have been refused: "denied EPERM" or "denied EACCES" for the ten operations and "no-address" for
// the public name. OPEN, an error of another kind (which proves nothing) and any other text are refused, and so is a missing probe.
func (p SwiftPins) Denied() error {
	if len(p.Probes) != len(swiftPinGroups[3]) {
		return fmt.Errorf("swift pins: %d probes, want %d", len(p.Probes), len(swiftPinGroups[3]))
	}
	for _, k := range swiftPinGroups[3] {
		v := p.Probes[k]
		ok := v == "denied EPERM" || v == "denied EACCES"
		if k == "probe_dns_public_name" {
			ok = v == "no-address"
		}
		if !ok {
			return fmt.Errorf("swift pins: %s is %q, not denied", k, v)
		}
	}
	return nil
}
