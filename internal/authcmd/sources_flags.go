package authcmd

import (
	"flag"
	"io"
	"strings"

	"underswell/internal/pkgsource"
)

// Dynamic sandbox slice 2 (or the CLI on the host): the package sources on the host. underswell sources runs these
// in a one-shot application container. A credential's value comes on stdin (--secret-stdin) or from a file
// (--secret-file), never from argv; no flag takes a value of it.

// sourceFlags are a sources command's parameters. None of them is a credential's value.
type sourceFlags struct {
	o                                      Options
	dir, id, caFile, credential, basicUser string
	secretFile                             string
	secretStdin, disabled                  bool
	revision                               int64
	src                                    pkgsource.Source
	patterns, projects                     listFlag
}

// listFlag is a flag given once per value.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

// sourceFlagSet defines every sources flag on f; parseSources refuses the ones cmd does not take.
func sourceFlagSet(cmd string, f *sourceFlags) *flag.FlagSet {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	for name, p := range map[string]*string{"username": &f.o.Username, "pg-password-file": &f.o.PGPasswordFile,
		"secrets-dir": &f.dir, "id": &f.id, "name": &f.src.Name, "kind": &f.src.Kind, "url": &f.src.URL,
		"mode": &f.src.Mode, "ca-file": &f.caFile, "credential": &f.credential, "basic-username": &f.basicUser,
		"secret-file": &f.secretFile} {
		fs.StringVar(p, name, "", "")
	}
	fs.StringVar(&f.o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&f.o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&f.o.PGDatabase, "pg-database", "underswell", "")
	fs.Int64Var(&f.revision, "revision", 0, "")
	fs.Var(&f.patterns, "pattern", "")
	fs.Var(&f.projects, "project", "")
	fs.BoolVar(&f.src.PrivateAddress, "private-address", false, "")
	fs.BoolVar(&f.src.IPLiteral, "ip-literal", false, "")
	fs.BoolVar(&f.disabled, "disabled", false, "")
	fs.BoolVar(&f.secretStdin, "secret-stdin", false, "")
	return fs
}
