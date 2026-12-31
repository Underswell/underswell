// Package authcmd is the one-time host command that creates the first account (acceptance 8). The
// person runs it on the host; no agent and no repository command runs it. The password comes from
// stdin or from the terminal with echo off, never from argv or the environment. The TOTP enrollment
// URI is printed once, on stdout only, and never logged.
package authcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

const usage = `usage: uw-auth first-account --username NAME --totp-key-file PATH --pg-password-file PATH [--with-totp]
                [--pg-host 127.0.0.1] [--pg-port 5432] [--pg-database underswell]
       uw-auth mint-pm-token --username NAME --totp-key-file PATH --pg-password-file PATH
                --out PATH --owner USER [--ttl 168h] [--pg-host ...] [--pg-port ...] [--pg-database ...]
       uw-auth revoke-pm-token --id ID --pg-password-file PATH [--pg-host ...] [--pg-port ...] [--pg-database ...]
The password is read from the terminal (typed twice, not echoed) or from stdin.
It is never accepted in argv or in the environment.
mint-owner-token: as mint-pm-token, for the owner's cli token (file 0400).
revoke-owner-token: as revoke-pm-token, for a cli token.
register-runner --name NAME; register-runner-token --runner RUNNER-UUID --id ID --digest SHA256-HEX [--ttl 168h];
revoke-runner-token --id ID; retire-runner --runner RUNNER-UUID; list-runners: the UW Vessel runners
  (each with --pg-password-file PATH and the --pg-* flags; only a token's digest is ever given).
sources-list, sources-add, sources-set, sources-remove, sources-credential: the package sources, run by underswell
  sources on the host, with --username (the first account), --secrets-dir DIR and the --pg-* flags; a credential's
  value is read from --secret-stdin or --secret-file, never from argv.
exclusions-add|exclusions-remove --project NAME --username NAME [--reason TEXT] PACKAGE..., exclusions-clear, exclusions-list: the project's
  package exclusions, run by underswell project exclude on the host, with --secrets-dir DIR (the reader and ledger passwords), the
  --pg-password-file and --username of the first account (a list too; another account is refused) and the --pg-* flags.
images-trust --host HOST --level untrusted-publisher|insecure-transport [--reason TEXT], images-untrust --host HOST,
  images-list: the image trust settings, run by underswell images on the host, with --username (the first account,
  not for the list) and the --pg-* flags.
mint-agent-token: as mint-pm-token, for an agent token (file 0600, the pm scopes).
revoke-agent-token: as revoke-pm-token, for an agent token.
password-link --username NAME --pg-password-file PATH [--pg-*]: prints the key of a link by which that account chooses a
  password, run by underswell password-link on the host.
totp-on [--code 6 DIGITS], totp-off: the first-account flags; the password is asked. totp-on prints the
  otpauth URI, then turns TOTP on with --code; totp-off turns it off. Off then on shows the same secret.`

// Options are the command's parameters. None of them is a secret: the passwords are in files.
type Options struct {
	Username, KeyFile                  string
	WithTOTP                           bool
	PGHost, PGDatabase, PGPasswordFile string
	PGPort                             int
}

// Opener gives the command its storage port, connected as uw_auth, and a close function.
type Opener func(context.Context, Options) (*storage.AuthStore, func(), error)

// IO is the command's streams and environment, and how mint-pm-token gives its token file to its owner (ChownToUser in the real binary).
type IO struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Env            []string
	Chown          func(f *os.File, owner string) error
	Exclusions     ExclusionsOpener // the exclusions commands' ports (DefaultExclusions in the real binary)
	line           *hostLine        // the command's line of "who did what" (host.go)
}

// Run runs the command and returns its exit code: 0 created, 1 refused or failed, 2 usage.
func Run(ctx context.Context, args []string, io IO, open Opener) int {
	io.line = newHostLine(args)
	code := dispatch(ctx, args, io, io.line.opener(open))
	if err := io.line.finish(ctx, code); err != nil {
		fmt.Fprintf(io.Stderr, "uw-auth: the result was not stored in the record of who did what: %v\n", err)
	}
	return code
}

// dispatch is Run without its line.
func dispatch(ctx context.Context, args []string, io IO, open Opener) int {
	fail := func(code int, format string, a ...any) int {
		fmt.Fprintf(io.Stderr, "uw-auth: "+format+"\n", a...)
		return code
	}
	if open == nil {
		return fail(1, "internal error: no storage opener")
	}
	if name, found := passwordInEnv(io.Env); found {
		return fail(2, "the environment variable %s looks like a password; a password is never read from the environment. Unset it and type the password at the prompt or pipe it on stdin", name)
	}
	if len(args) == 0 || (args[0] != "first-account" && args[0] != "mint-pm-token" && args[0] != "mint-owner-token" && args[0] != "revoke-pm-token" && args[0] != "revoke-owner-token" && args[0] != "mint-agent-token" && args[0] != "revoke-agent-token" && !runnerCommands[args[0]] && !totpCommands[args[0]] && !sourceCommands[args[0]] && !imageCommands[args[0]] && !exclusionCommands[args[0]] && args[0] != "password-link") {
		return fail(2, "%s", usage)
	}
	if passwordInArgv(args[1:]) {
		return fail(2, "a password is never given in argv; type it at the prompt or pipe it on stdin")
	}
	if args[0] == "password-link" {
		return linkCmd(ctx, args[1:], io, open, fail)
	}
	if totpCommands[args[0]] {
		return totpCmd(ctx, args, io, open, fail)
	}
	if sourceCommands[args[0]] {
		return sourcesCmd(ctx, args, io, open, fail)
	}
	if imageCommands[args[0]] {
		return imagesCmd(ctx, args, io, open, fail)
	}
	if exclusionCommands[args[0]] {
		return exclusionsCmd(ctx, args, io, fail)
	}
	if runnerCommands[args[0]] {
		return runnerCmd(ctx, args, io, open, fail)
	}
	if args[0] == "mint-pm-token" {
		return mintToken(ctx, args[1:], io, open, fail, pmMint)
	}
	if args[0] == "mint-owner-token" {
		return mintToken(ctx, args[1:], io, open, fail, ownerMint)
	}
	if args[0] == "revoke-pm-token" {
		return revokePM(ctx, args[1:], io, open, fail)
	}
	if args[0] == "revoke-owner-token" {
		return revokeOwner(ctx, args[1:], io, open, fail)
	}
	if args[0] == "mint-agent-token" {
		return mintToken(ctx, args[1:], io, open, fail, agentMint)
	}
	if args[0] == "revoke-agent-token" {
		return revokeAgent(ctx, args[1:], io, open, fail)
	}
	o, err := parse(args[1:])
	if err != nil {
		return fail(2, "%v\n%s", err, usage)
	}
	if err := auth.ValidateUsername(o.Username); err != nil {
		return fail(2, "%v", err)
	}
	password, err := readPassword(io.Stdin, io.Stderr)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer clear(password)
	if err := auth.ValidatePassword(password); err != nil {
		return fail(1, "%v", err)
	}
	store, closeStore, err := open(ctx, o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	svc, err := auth.New(auth.Config{Store: store, Key: auth.FileKey(o.KeyFile), Clock: time.Now})
	if err != nil {
		return fail(1, "%v", err)
	}
	create := svc.CreateFirstAccountWithoutTOTP
	if o.WithTOTP {
		create = svc.CreateFirstAccount
	}
	e, err := create(ctx, o.Username, password)
	if err != nil {
		io.line.failed(err)
	}
	if errors.Is(err, storage.ErrFirstAccountExists) {
		return fail(1, "the first account already exists; this command creates only the first one")
	}
	if err != nil {
		return fail(1, "%v", err)
	}
	io.line.aboutAccount(e.AccountID)
	if e.URI == "" {
		fmt.Fprintln(io.Stdout, "The first account "+e.Username+" was created without TOTP: it signs in with its password alone. uw-auth totp-on turns TOTP on.")
		return 0
	}
	fmt.Fprintf(io.Stdout, "The first account %q was created.\n"+
		"Enroll TOTP now: add this URI to an authenticator app. It holds the TOTP secret,\n"+
		"is shown only this once and is never logged.\n\n%s\n", e.Username, e.URI)
	return 0
}

func parse(args []string) (Options, error) {
	o := Options{}
	fs := flag.NewFlagSet("first-account", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Username, "username", "", "")
	fs.StringVar(&o.KeyFile, "totp-key-file", "", "")
	fs.StringVar(&o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&o.PGDatabase, "pg-database", "underswell", "")
	fs.StringVar(&o.PGPasswordFile, "pg-password-file", "", "")
	fs.BoolVar(&o.WithTOTP, "with-totp", false, "")
	if err := fs.Parse(args); err != nil {
		// The flag package's error can quote a value; name only that the arguments are wrong.
		return Options{}, errors.New("unknown flag or bad flag value")
	}
	if fs.NArg() > 0 {
		return Options{}, errors.New("unexpected argument; a password is never given in argv")
	}
	if o.Username == "" || o.KeyFile == "" {
		return Options{}, errors.New("--username and --totp-key-file are required")
	}
	return o, nil
}

func passwordInEnv(env []string) (string, bool) {
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(name)
		if value != "" && (strings.Contains(upper, "PASSWORD") || strings.Contains(upper, "PASSWD")) && !strings.HasSuffix(upper, "_FILE") {
			return name, true
		}
	}
	return "", false
}

func passwordInArgv(args []string) bool {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name, _, _ := strings.Cut(strings.ToLower(strings.TrimLeft(a, "-")), "=")
		// A flag that names a file holds a path, not a password (--pg-password-file).
		isFile := strings.HasSuffix(name, "-file") || strings.HasSuffix(name, "_file")
		if !isFile && (strings.Contains(name, "pass") || name == "pw" || name == "pwd") {
			return true
		}
	}
	return false
}

// DefaultOpener connects as uw_auth with the password read from Options.PGPasswordFile.
func DefaultOpener(ctx context.Context, o Options) (*storage.AuthStore, func(), error) {
	if o.PGPasswordFile == "" {
		return nil, nil, errors.New("--pg-password-file is required: the file that holds the uw_auth password")
	}
	pw, err := os.ReadFile(o.PGPasswordFile)
	if err != nil {
		return nil, nil, fmt.Errorf("uw_auth password file: %w", err)
	}
	conn := storage.Conn{Host: o.PGHost, Port: o.PGPort, Database: o.PGDatabase, User: storage.RoleAuth, Password: strings.TrimSpace(string(pw))}
	clear(pw)
	pool, err := storage.Connect(ctx, conn, storage.SchemaName)
	if err != nil {
		return nil, nil, err
	}
	return storage.NewAuthStore(pool), pool.Close, nil
}
