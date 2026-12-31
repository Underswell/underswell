package authcmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"underswell/internal/did"
)

// revokeOwner is uw-auth revoke-owner-token, the twin of revoke-pm-token for a cli token; it needs
// no key file.
func revokeOwner(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	o := Options{}
	var id string
	fs := flag.NewFlagSet("revoke-owner-token", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&id, "id", "", "")
	fs.StringVar(&o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&o.PGDatabase, "pg-database", "underswell", "")
	fs.StringVar(&o.PGPasswordFile, "pg-password-file", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || !tokenID.MatchString(id) {
		return fail(2, "--id must be a token id (16 lowercase hex characters); no other argument\n%s", usage)
	}
	std.line.about(did.Thing{Kind: did.TokenThing, ID: id})
	store, closeStore, err := open(ctx, o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	std.line.aboutHolder(ctx, store, id)
	revoked, err := store.RevokeCLIBearer(ctx, id)
	if err == nil && !revoked {
		std.line.gone(store.BearerRevoked(ctx, id, "cli"))
		err = fmt.Errorf("no live owner token %s", id)
	}
	if err != nil {
		return fail(1, "%v", err)
	}
	fmt.Fprintf(std.Stdout, "owner token %s revoked\n", id)
	return 0
}
