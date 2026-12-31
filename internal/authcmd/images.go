package authcmd

import (
	"context"
	"fmt"
	"io"
	"time"
	"underswell/internal/did"

	"underswell/internal/imagetrust"
)

// trustStore is what the images commands need of the uw_auth store (storage.AuthStore).
type trustStore interface {
	imagetrust.Store
	OwnerAccount(ctx context.Context, username string) (string, error)
}

// imagesCmd parses, opens the store and runs an images command on imagetrust.Service, the API's one apply.
func imagesCmd(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	f, err := parseImages(args[0], args[1:])
	if err != nil {
		return fail(2, "%s: %v%s%s", args[0], err, nl, usage)
	}
	if imagetrust.CheckHost(f.host) == nil {
		std.line.about(did.Thing{Kind: did.ImageThing, Name: f.host})
	} else {
		std.line.say(did.Refused)
	}
	if args[0] == "images-trust" && (imagetrust.CheckLevel(f.level) != nil || imagetrust.CheckReason(f.reason) != nil) {
		std.line.say(did.Refused)
	}
	store, closeStore, err := open(ctx, f.o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	if err := runImages(ctx, args[0], f, std, store); err != nil {
		std.line.failed(err)
		return fail(1, "%s: %v", args[0], err)
	}
	return 0
}

// runImages applies the change for the first account, the way host, and prints the setting as stored after it (a
// removal, its host and revision); a list prints the live settings and needs no account.
func runImages(ctx context.Context, cmd string, f imageFlags, std IO, store trustStore) error {
	svc := imagetrust.Service{Store: store}
	if cmd == "images-list" {
		all, err := svc.List(ctx)
		for _, s := range all {
			printTrust(std.Stdout, s)
		}
		return err
	}
	owner, err := store.OwnerAccount(ctx, f.o.Username)
	if err != nil {
		return err
	}
	by := imagetrust.Actor{AccountID: owner, Via: "host"}
	var got imagetrust.Setting
	if cmd == "images-untrust" {
		if got, err = svc.Remove(ctx, f.host, by); err == nil {
			fmt.Fprintf(std.Stdout, "%s removed revision %d%s", got.Host, got.Revision, nl)
		}
		return err
	}
	if got, err = svc.Set(ctx, f.host, f.level, f.reason, by); err == nil {
		if got.Unchanged {
			std.line.say(did.Already)
		}
		printTrust(std.Stdout, got)
	}
	return err
}

// printTrust is one line of a setting: the host first, then the level, the revision, when it was set and the reason
// quoted last, so the first three words are enough to read it.
func printTrust(w io.Writer, s imagetrust.Setting) {
	fmt.Fprintf(w, "%s level %s revision %d set %s reason %q%s", s.Host, s.Level, s.Revision,
		s.SetAt.UTC().Format(time.RFC3339), s.Reason, nl)
}
