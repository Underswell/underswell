package installcli

import (
	"errors"
	"os"
	"strings"
)

// Plan CLI1: underswell sources SUB runs uw-auth sources-SUB in a one-shot container on this command's own streams.
// Only known flags pass on, so no credential's value reaches argv. A named file (--secret-file, --ca-file) is bound
// read-only at a fixed place; neither its bytes nor those of --secret-stdin (a pipe, never a terminal, which would
// echo) pass through this command.

var sourceSubs = map[string]bool{"list": true, "add": true, "set": true, "remove": true, "credential": true}

// The flags underswell sources passes on, with a value and without, and the fixed place of a named file.
var (
	sourceValueFlags = map[string]bool{"name": true, "kind": true, "url": true, "mode": true, "pattern": true, "project": true,
		"ca-file": true, "id": true, "revision": true, "credential": true, "basic-username": true, "secret-file": true}
	sourceBoolFlags = map[string]bool{"private-address": true, "ip-literal": true, "disabled": true, "secret-stdin": true}
	sourceFiles     = map[string]string{"secret-file": "/run/uw-source/secret", "ca-file": "/run/uw-source/ca.pem"}
)

// parseSources reads sources SUB, then flags of the form --NAME VALUE or --NAME only; Run passes them on.
func parseSources(rest []string) (Command, error) {
	if len(rest) == 0 || !sourceSubs[rest[0]] {
		return Command{}, errors.New("sources takes list, add, set, remove or credential, then its flags")
	}
	for i := 1; i < len(rest); i++ {
		name := strings.TrimPrefix(rest[i], "--")
		switch {
		case name != rest[i] && sourceBoolFlags[name]:
		case name != rest[i] && sourceValueFlags[name] && i+1 < len(rest):
			i++
		default:
			return Command{}, errors.New("sources: each flag is --NAME VALUE or --NAME, of the ones it takes; a credential's value is never given in argv")
		}
	}
	return Command{Name: "sources", Value: rest[0]}, nil
}

// sourceArgs binds a named file read-only at its fixed place: a plain absolute path of a regular file, no link.
func sourceArgs(args []string) (flags, binds []string, err error) {
	for i := 0; i < len(args); i++ {
		name := strings.TrimPrefix(args[i], "--")
		flags = append(flags, args[i])
		if sourceBoolFlags[name] {
			continue
		}
		i++
		v := args[i]
		if place, named := sourceFiles[name]; named {
			if fi, err := os.Lstat(v); !socketPattern.MatchString(v) || err != nil || !fi.Mode().IsRegular() {
				return nil, nil, errors.New("--" + name + " names a plain absolute path of a regular file (a link is refused)")
			}
			binds = append(binds, "--mount=type=bind,source="+v+",target="+place+",readonly")
			v = place
		}
		flags = append(flags, v)
	}
	return flags, binds, nil
}
