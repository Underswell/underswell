package authcmd

import (
	"errors"
	"flag"
	"io"
	"slices"
	"strings"
)

// The project exclusions on the host. underswell project exclude and underswell project exclusions run these in a
// one-shot application container. The packages come after the flags; none of it is a secret.

var exclusionCommands = map[string]bool{"exclusions-add": true, "exclusions-remove": true, "exclusions-clear": true, "exclusions-list": true}

// exclusionFlagNames are the flags each exclusions command takes besides exclusionCommon; any other is refused.
var exclusionFlagNames = map[string]string{
	"exclusions-add":    "username reason",
	"exclusions-remove": "username reason",
	"exclusions-clear":  "username reason",
	"exclusions-list":   "username",
}

const exclusionCommon = "project secrets-dir pg-password-file pg-host pg-port pg-database"

// exclusionFlags are an exclusions command's parameters.
type exclusionFlags struct {
	o                    Options
	dir, project, reason string
	names                []string
}

// parseExclusions reads the flags of cmd: only its own and the common ones, then the packages for add and remove only.
// Whether a name is a package name is the service's check.
func parseExclusions(cmd string, args []string) (exclusionFlags, error) {
	f := exclusionFlags{}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	for name, p := range map[string]*string{"username": &f.o.Username, "pg-password-file": &f.o.PGPasswordFile,
		"project": &f.project, "secrets-dir": &f.dir, "reason": &f.reason} {
		fs.StringVar(p, name, "", "")
	}
	fs.StringVar(&f.o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&f.o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&f.o.PGDatabase, "pg-database", "underswell", "")
	if err := fs.Parse(args); err != nil {
		return f, errors.New("unknown flag or bad flag value")
	}
	f.names = fs.Args()
	own := strings.Fields(exclusionCommon + " " + exclusionFlagNames[cmd])
	var stray []string
	fs.Visit(func(fl *flag.Flag) {
		if !slices.Contains(own, fl.Name) {
			stray = append(stray, "--"+fl.Name)
		}
	})
	needNames := cmd == "exclusions-add" || cmd == "exclusions-remove"
	switch {
	case len(stray) > 0:
		return f, errors.New(cmd + " does not take " + strings.Join(stray, " "))
	case f.project == "" || f.dir == "":
		return f, errors.New("--project and --secrets-dir are required")
	case f.o.Username == "":
		return f, errors.New("--username is required")
	case needNames != (len(f.names) > 0):
		return f, errors.New("add and remove take the packages, clear and list take none")
	}
	return f, nil
}
