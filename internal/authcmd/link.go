package authcmd

// password-link: the way in when nobody signed in can make a link, as for the first account. The command prints only
// the key; only its digest is stored. It is run by underswell password-link on the host.

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"underswell/internal/auth"
	"underswell/internal/onekey"
	"underswell/internal/storage"
)

func linkCmd(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	var o Options
	fs := flag.NewFlagSet("password-link", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Username, "username", "", "")
	fs.StringVar(&o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&o.PGDatabase, "pg-database", "underswell", "")
	fs.StringVar(&o.PGPasswordFile, "pg-password-file", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return fail(2, "password-link: unknown flag, bad value or unexpected argument\n%s", usage)
	}
	if err := auth.ValidateUsername(o.Username); err != nil {
		std.line.silence() // as parsed, it changes nothing
		return fail(2, "%v", err)
	}
	key, err := onekey.NewCode(rand.Reader)
	if err != nil {
		return fail(1, "%v", err)
	}
	store, closeStore, err := open(ctx, o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	bounded, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	id, err := std.line.link(bounded, store, storage.NewLink{Username: o.Username, KeyDigest: onekey.Sum(key)})
	if err != nil {
		std.line.failed(err)
		if errors.Is(err, storage.ErrNoAccount) {
			return fail(1, "password-link: %v; nothing was changed", err)
		}
		// A connection lost while the change was committed leaves it made or not.
		return fail(1, "password-link: %v; it is not known whether a link was made and the former one ended: run it again, only the newest works", err)
	}
	std.line.aboutAccount(id)
	if _, err := fmt.Fprintln(std.Stdout, key); err != nil {
		return fail(1, "password-link: the key could not be written: %v; run it again", err)
	}
	return 0
}

// link stores the link under the command's line, which the database reads for who made it.
func (l *hostLine) link(ctx context.Context, store *storage.AuthStore, n storage.NewLink) (string, error) {
	n.ID = auth.NewID()
	return store.HostPasswordLink(ctx, l.id, n)
}
