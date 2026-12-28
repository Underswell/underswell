package authcmd

import (
	"errors"
	"flag"
	"io"
	"slices"
	"strings"
)

// Dynamic sandbox slice 2 (design addendum 3.4): the image trust settings on the host. underswell images runs these
// in a one-shot application container. A setting holds a host, a level and a reason: none of them is a secret, so
// all come in flags.

var imageCommands = map[string]bool{"images-trust": true, "images-untrust": true, "images-list": true}

// imageFlagNames are the flags each images command takes besides imageCommon; any other is refused.
var imageFlagNames = map[string]string{
	"images-trust":   "host level reason",
	"images-untrust": "host",
	"images-list":    "",
}

const imageCommon = "username pg-password-file pg-host pg-port pg-database"

// imageFlags are an images command's parameters.
type imageFlags struct {
	o                   Options
	host, level, reason string
}

// parseImages reads the flags of cmd: only its own and the common ones, no argument; trust and untrust name the
// account and the host, trust a level too. Whether the host, level and reason are valid is the service's check.
func parseImages(cmd string, args []string) (imageFlags, error) {
	f := imageFlags{}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	for name, p := range map[string]*string{"username": &f.o.Username, "pg-password-file": &f.o.PGPasswordFile,
		"host": &f.host, "level": &f.level, "reason": &f.reason} {
		fs.StringVar(p, name, "", "")
	}
	fs.StringVar(&f.o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&f.o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&f.o.PGDatabase, "pg-database", "underswell", "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return f, errors.New("unknown flag, bad flag value or an argument")
	}
	own := strings.Fields(imageCommon + " " + imageFlagNames[cmd])
	var stray []string
	fs.Visit(func(fl *flag.Flag) {
		if !slices.Contains(own, fl.Name) {
			stray = append(stray, "--"+fl.Name)
		}
	})
	switch {
	case len(stray) > 0:
		return f, errors.New(cmd + " does not take " + strings.Join(stray, " "))
	case cmd != "images-list" && (f.o.Username == "" || f.host == ""):
		return f, errors.New("--username and --host are required")
	case cmd == "images-trust" && f.level == "":
		return f, errors.New("--level is required: untrusted-publisher or insecure-transport")
	}
	return f, nil
}
