package authcmd

import (
	"context"
	"fmt"
	"time"

	"underswell/internal/auth"
)

// totpCmd runs totp-on (no --code: print the URI, change nothing; --code: turn TOTP on) or
// totp-off, with the account's password read as first-account reads it.
func totpCmd(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	o, code, err := totpFlags(args)
	if err != nil {
		return fail(2, "%s: %v%s%s", args[0], err, nl, usage)
	}
	password, err := readPassword(std.Stdin, std.Stderr)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer clear(password)
	store, closeStore, err := open(ctx, o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	svc, err := auth.New(auth.Config{Store: store, Key: auth.FileKey(o.KeyFile), Clock: time.Now})
	if err != nil {
		return fail(1, "%v", err)
	}
	said := "TOTP is on for " + o.Username + ": sign-in asks for its code."
	switch {
	case args[0] == "totp-off":
		err = svc.TurnTOTPOff(ctx, o.Username, password)
		said = "TOTP is off for " + o.Username + ": it signs in with its password alone."
	case code == "":
		var uri string
		uri, err = svc.TOTPEnrollment(ctx, o.Username, password)
		said = "Add this URI to an authenticator app (it holds the secret, never logged):" + nl + nl + uri + nl + nl +
			"TOTP stays off until uw-auth totp-on --code CODE."
	default:
		err = svc.TurnTOTPOn(ctx, o.Username, password, code)
	}
	if err != nil {
		return fail(1, "%s: %v; nothing was changed", args[0], err)
	}
	fmt.Fprintln(std.Stdout, said)
	return 0
}
