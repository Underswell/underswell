package installcli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"underswell/internal/imagetrust"
)

// trustAsk holds a parsed images subcommand and its arguments.
type trustAsk struct {
	sub, host, level, reason string
	apply, volumes           bool   // gc: --apply and --volumes
	eco, version, digest     string // pin: the ecosystem and version; deny: the digest
	on                       bool   // pinned: on or off
}

var (
	pinWord    = regexp.MustCompile("^[a-z]+(-[a-z]+)*$")
	pinVersion = regexp.MustCompile("^[0-9]+([.][0-9]+)?$")
)

// readTrust reads and validates the arguments after images.
func readTrust(rest []string) (trustAsk, error) {
	if len(rest) == 0 {
		return trustAsk{}, errors.New("images requires a subcommand: list, gc, pin, pinned, deny, untrust, or trust")
	}
	ask := trustAsk{sub: rest[0]}
	args := rest[1:]
	switch ask.sub {
	case "list":
		if len(args) != 0 {
			return trustAsk{}, errors.New("images list takes no arguments")
		}
	case "gc":
		for _, a := range args {
			switch {
			case a == "--apply" && !ask.apply:
				ask.apply = true
			case a == "--volumes" && !ask.volumes:
				ask.volumes = true
			default:
				return trustAsk{}, fmt.Errorf("images gc takes --apply and --volumes, each once: %q", a)
			}
		}
	case "pin":
		if len(args) != 2 || !pinWord.MatchString(args[0]) || !pinVersion.MatchString(args[1]) {
			return trustAsk{}, errors.New("images pin takes an ecosystem and a version, such as jvm 21")
		}
		ask.eco, ask.version = args[0], args[1]
	case "pinned":
		if len(args) != 1 || args[0] != "on" && args[0] != "off" {
			return trustAsk{}, errors.New("images pinned takes on or off")
		}
		ask.on = args[0] == "on"
	case "deny":
		if len(args) != 1 || !pinDigest.MatchString(args[0]) {
			return trustAsk{}, errors.New("images deny takes one digest, sha256: and 64 hex digits")
		}
		ask.digest = args[0]
	case "untrust":
		if len(args) != 1 {
			return trustAsk{}, errors.New("images untrust takes one host")
		}
		ask.host = args[0]
		if err := imagetrust.CheckHost(ask.host); err != nil {
			return trustAsk{}, err
		}
	case "trust":
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			return trustAsk{}, errors.New("images trust requires a host before its flags")
		}
		ask.host, args = args[0], args[1:]
		hasReason := false
		for i := 0; i < len(args); i++ {
			switch flag := args[i]; flag {
			case "--untrusted-publisher", "--insecure-transport":
				if ask.level != "" {
					return trustAsk{}, errors.New("images trust takes exactly one level flag")
				}
				ask.level = strings.TrimPrefix(flag, "--")
			case "--reason":
				if hasReason || i+1 == len(args) {
					return trustAsk{}, errors.New("images trust takes at most one --reason followed by text")
				}
				i++
				ask.reason = args[i]
				hasReason = true
			default:
				return trustAsk{}, fmt.Errorf("unexpected images trust argument %q", flag)
			}
		}
		if ask.level == "" {
			return trustAsk{}, errors.New("images trust requires --untrusted-publisher or --insecure-transport")
		}
		if err := imagetrust.Check(ask.host, ask.level, ask.reason); err != nil {
			return trustAsk{}, err
		}
	default:
		return trustAsk{}, fmt.Errorf("unknown images subcommand %q", ask.sub)
	}
	return ask, nil
}

// parseTrust returns the command for a validated images subcommand.
func parseTrust(rest []string) (Command, error) {
	ask, err := readTrust(rest)
	if err != nil {
		return Command{}, err
	}
	return Command{Name: "images", Value: ask.sub}, nil
}
