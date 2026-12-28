package main

import (
	"fmt"
	"strings"
)

// pinsMaxBytes bounds the whole output of the pins verb: there are four ordered groups of unique
// "key value" lines, under 4 KiB and untruncated.
const pinsMaxBytes = 4096

// The four groups in output order, each with its keys in output order. Group one is per run,
// group two is the measured projection the environment digest covers, group three is checked
// against the approved row, group four holds the native probes (pins_probe.go).
var pinGroups = [][]string{
	{"execution_id", "workspace", "user", "uid"},
	{
		"runner_sha256", "helper_sha256", "profile_sha256", "product_version", "product_build_version",
		"uname_release", "uname_machine", "sip_status", "swift_version", "swift_frontend_sha256",
		"swift_package_sha256", "swift_driver_sha256", "clang_sha256", "testing_libraries_sha256",
		"clt_ld_sha256", "sdk_settings_sha256", "toolchain_manifest_sha256", "sdk_manifest_sha256",
		"clt_bin_manifest_sha256",
	},
	{"toolchain_path", "sdk_name"},
	pinProbeKeys,
}

// renderPins writes every key of every group once, in order, as "key value" lines with one LF each.
// A missing, extra, empty or non-printable value, or an output of pinsMaxBytes or more, is an error
// and nothing is written.
func renderPins(values map[string]string) (string, error) {
	var out strings.Builder
	seen := 0
	for _, group := range pinGroups {
		for _, key := range group {
			v, ok := values[key]
			if !ok || v == "" || v != strings.TrimSpace(v) {
				return "", fmt.Errorf("pins: value of %s is missing, empty or padded", key)
			}
			for _, c := range []byte(v) {
				if c < 32 || c > 126 {
					return "", fmt.Errorf("pins: value of %s holds the byte %d", key, c)
				}
			}
			out.WriteString(key + " " + v + string(rune(10)))
			seen++
		}
	}
	if len(values) != seen {
		return "", fmt.Errorf("pins: %d values for %d keys", len(values), seen)
	}
	if out.Len() >= pinsMaxBytes {
		return "", fmt.Errorf("pins: %d bytes, the bound is under %d", out.Len(), pinsMaxBytes)
	}
	return out.String(), nil
}
