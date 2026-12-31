package authcmd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// certainlyUnchanged is an error that is found before any write, or says that there was nothing to change.
func certainlyUnchanged(err error) bool {
	return slices.ContainsFunc([]error{auth.ErrUnauthenticated, auth.ErrRateLimited, auth.ErrInvalidCode, auth.ErrTOTPAlreadyOn,
		auth.ErrTOTPAlreadyOff, storage.ErrNoAccount}, func(k error) bool { return errors.Is(err, k) })
}

// totpCmd runs totp-on (no --code: print the URI, change nothing; --code: turn TOTP on) or
// totp-off, with the account's password read as first-account reads it.
func totpCmd(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	o, code, err := totpFlags(args)
	if err != nil {
		return fail(2, "%s: %v%s%s", args[0], err, nl, usage)
	}
	if args[0] == "totp-on" && code == "" {
		std.line.silence() // only the address is printed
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
	std.line.aboutUser(ctx, store, o.Username)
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
		std.line.failed(err)
		// the address only writes nothing; else a connection lost while the change was committed leaves it made or not
		if args[0] == "totp-on" && code == "" || certainlyUnchanged(err) {
			return fail(1, "%s: %v; nothing was changed", args[0], err)
		}
		return fail(1, "%s: %v; it is not known whether TOTP was changed: run it again, it says if it already was", args[0], err)
	}
	fmt.Fprintln(std.Stdout, said)
	return 0
}
