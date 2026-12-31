package authcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"underswell/internal/did"
)

var tokenID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// revokePM is uw-auth revoke-pm-token: it revokes a live pm token by id and nothing else; it needs
// no key file.
func revokePM(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	o := Options{}
	var id string
	fs := flag.NewFlagSet("revoke-pm-token", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&id, "id", "", "")
	fs.StringVar(&o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&o.PGDatabase, "pg-database", "underswell", "")
	fs.StringVar(&o.PGPasswordFile, "pg-password-file", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || !tokenID.MatchString(id) {
		return fail(2, "%v\n%s", errors.New("--id must be a token id (16 lowercase hex characters); no other argument"), usage)
	}
	std.line.about(did.Thing{Kind: did.TokenThing, ID: id})
	store, closeStore, err := open(ctx, o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	std.line.aboutHolder(ctx, store, id)
	revoked, err := store.RevokePMBearer(ctx, id)
	if err != nil {
		return fail(1, "%v", err)
	}
	if !revoked {
		std.line.gone(store.BearerRevoked(ctx, id, "pm"))
		return fail(1, "no live pm token %s", id)
	}
	fmt.Fprintf(std.Stdout, "pm token %s revoked\n", id)
	return 0
}
