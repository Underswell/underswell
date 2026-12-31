package authcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"underswell/internal/auth"
	"underswell/internal/authstate"
	"underswell/internal/did"
)

// mintToken is uw-auth mint-pm-token and mint-owner-token: it creates the token file, which must not exist, gives it to
// its owner, and only then mints a token of k and writes one "Authorization: Bearer" line to it. The secret is never
// printed. If the line cannot be written the token is revoked, so no live token is left that nobody holds.
func mintToken(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int, k mintKind) int {
	o, out, owner, ttl, err := parseMint(args)
	if err != nil {
		return fail(2, "%v\n%s", err, usage)
	}
	if std.Chown == nil {
		return fail(1, "internal error: no chown")
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, k.mode)
	if err != nil {
		return fail(1, "create the token file (it must not exist): %v", err)
	}
	defer f.Close()
	left := "; nothing was minted and the empty file " + out + " is left: remove it before the next run"
	if err := std.Chown(f, owner); err != nil {
		return fail(1, "give the token file to %s: %v%s", owner, err, left)
	}
	store, closeStore, err := open(ctx, o)
	if err != nil {
		return fail(1, "%v%s", err, left)
	}
	defer closeStore()
	svc, err := auth.New(auth.Config{Store: store, Key: auth.FileKey(o.KeyFile), Clock: time.Now})
	if err != nil {
		return fail(1, "%v%s", err, left)
	}
	std.line.aboutUser(ctx, store, o.Username)
	if err := authstate.ValidateBearerTTL(ttl); err != nil {
		return fail(1, "%v%s", err, left)
	}
	issued, err := k.mint(svc, ctx, o.Username, ttl)
	if certainlyUnchanged(err) {
		return fail(1, "%v%s", err, left)
	}
	if err != nil {
		// A connection lost while the token was committed leaves it made or not; its secret was only in this process.
		return fail(1, "%v; it is not known whether a token was made: no file holds it, so nobody can use it; remove the empty file %s and run it again", err, out)
	}
	std.line.about(did.Thing{Kind: did.TokenThing, ID: issued.ID})
	if err := writeToken(f, issued.Token); err != nil {
		if _, rerr := k.revoke(store, ctx, issued.ID); rerr != nil {
			return fail(1, "write the token file: %v; revoking %s token %s failed too: %v", err, k.name, issued.ID, rerr)
		}
		return fail(1, "write the token file: %v; %s token %s was revoked", err, k.name, issued.ID)
	}
	fmt.Fprintf(std.Stdout, "%s token %s minted for %s, expires %s\n", k.name, issued.ID, o.Username, issued.Expires.UTC().Format(time.RFC3339))
	return 0
}

// writeToken writes the header line, makes it durable and closes the file.
func writeToken(f *os.File, token string) error {
	if _, err := fmt.Fprintf(f, "Authorization: Bearer %s\n", token); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

func parseMint(args []string) (o Options, out, owner string, ttl time.Duration, err error) {
	fs := flag.NewFlagSet("mint-pm-token", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Username, "username", "", "")
	fs.StringVar(&o.KeyFile, "totp-key-file", "", "")
	fs.StringVar(&o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&o.PGDatabase, "pg-database", "underswell", "")
	fs.StringVar(&o.PGPasswordFile, "pg-password-file", "", "")
	fs.StringVar(&out, "out", "", "")
	fs.StringVar(&owner, "owner", "", "")
	fs.DurationVar(&ttl, "ttl", authstate.DefaultBearerTTL, "")
	if perr := fs.Parse(args); perr != nil || fs.NArg() > 0 {
		// The flag package's error can quote a value; name only that the arguments are wrong.
		return Options{}, "", "", 0, errors.New("unknown flag, bad flag value or unexpected argument")
	}
	if o.Username == "" || o.KeyFile == "" || out == "" || owner == "" {
		return Options{}, "", "", 0, errors.New("--username, --totp-key-file, --out and --owner are required")
	}
	return o, out, owner, ttl, nil
}
