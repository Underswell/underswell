package authcmd

import (
	"errors"
	"flag"
	"slices"
	"strings"
)

var sourceCommands = map[string]bool{"sources-list": true, "sources-add": true, "sources-set": true, "sources-remove": true, "sources-credential": true}

// sourceFlagNames are the flags each sources command takes besides sourceCommon; any other is refused.
var sourceFlagNames = map[string]string{
	"sources-list":       "",
	"sources-add":        "name kind url mode pattern project ca-file private-address ip-literal disabled",
	"sources-set":        "id revision name kind url mode pattern project ca-file private-address ip-literal disabled",
	"sources-remove":     "id revision",
	"sources-credential": "id revision credential basic-username secret-stdin secret-file",
}

const sourceCommon = "username pg-password-file pg-host pg-port pg-database secrets-dir"

// parseSources reads the flags of cmd: only its own and the common ones, no argument; the change's target for set,
// remove and credential only; a basic or token credential from exactly one source of its value.
func parseSources(cmd string, args []string) (sourceFlags, error) {
	f := sourceFlags{}
	fs := sourceFlagSet(cmd, &f)
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return f, errors.New("unknown flag, bad flag value or an argument; a value is never given in argv")
	}
	own := strings.Fields(sourceCommon + " " + sourceFlagNames[cmd])
	var stray []string
	fs.Visit(func(fl *flag.Flag) {
		if !slices.Contains(own, fl.Name) {
			stray = append(stray, "--"+fl.Name)
		}
	})
	f.src.Patterns, f.src.Projects, f.src.Enabled = f.patterns, f.projects, !f.disabled
	target := strings.HasPrefix(sourceFlagNames[cmd], "id")
	switch {
	case len(stray) > 0:
		return f, errors.New(cmd + " does not take " + strings.Join(stray, " "))
	case cmd != "sources-list" && (f.o.Username == "" || f.dir == ""):
		return f, errors.New("--username and --secrets-dir are required")
	case target != (f.id != "" && f.revision > 0):
		return f, errors.New("--id and --revision (from 1) name the source and its revision, for set, remove and credential only")
	case f.secretStdin && f.secretFile != "":
		return f, errors.New("give --secret-stdin or --secret-file, not both")
	case cmd == "sources-credential" && (f.credential == "none") != (!f.secretStdin && f.secretFile == ""):
		return f, errors.New("a basic or token credential is read from --secret-stdin or --secret-file; none from neither")
	}
	return f, nil
}
