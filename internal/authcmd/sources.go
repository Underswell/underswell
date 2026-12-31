package authcmd

import (
	"context"

	"underswell/internal/did"

	"underswell/internal/pkgsource"
)

// sourceStore is what the sources commands need of the uw_auth store (storage.AuthStore).
type sourceStore interface {
	pkgsource.Store
	OwnerAccount(ctx context.Context, username string) (string, error)
}

// sourcesCmd parses, opens the store and runs a sources command on pkgsource.Service, the API's one apply, with
// the credential files in --secrets-dir (the source-secrets volume). Nothing it prints holds a credential's value.
func sourcesCmd(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	f, err := parseSources(args[0], args[1:])
	if err != nil {
		return fail(2, "%s: %v%s%s", args[0], err, nl, usage)
	}
	switch {
	case args[0] == "sources-add" && pkgsource.ValidName(f.src.Name):
		std.line.about(did.Thing{Kind: did.SourceThing, Name: f.src.Name})
	case args[0] != "sources-add" && runnerID.MatchString(f.id): // a uuid
		std.line.about(did.Thing{Kind: did.SourceThing, ID: f.id})
	default:
		std.line.say(did.Refused) // what was given as the name or the id is not one, and is not written
	}
	store, closeStore, err := open(ctx, f.o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	if err := runSources(ctx, args[0], f, std, store, pkgsource.Dir{Path: f.dir}); err != nil {
		std.line.failed(err)
		return fail(1, "%s: %v", args[0], err)
	}
	return 0
}

// runSources applies the change for the first account, the way host, and prints the source as stored after it.
func runSources(ctx context.Context, cmd string, f sourceFlags, std IO, store sourceStore, secrets pkgsource.Secrets) error {
	svc := pkgsource.Service{Store: store, Secrets: secrets}
	if cmd == "sources-list" {
		all, err := svc.List(ctx)
		for _, s := range all {
			printSource(std.Stdout, s)
		}
		return err
	}
	owner, err := store.OwnerAccount(ctx, f.o.Username)
	if err != nil {
		return err
	}
	by := pkgsource.Actor{AccountID: owner, Via: "host"}
	if f.caFile != "" {
		if f.src.CA, err = readSmall(f.caFile, 65536, "the CA file"); err != nil {
			std.line.say(did.Refused) // nothing was written
			return err
		}
	}
	var got pkgsource.Stored
	switch cmd {
	case "sources-add":
		got, err = svc.Add(ctx, f.src, by)
	case "sources-set":
		got, err = svc.Set(ctx, f.id, f.revision, f.src, by)
	case "sources-remove":
		got, err = svc.Remove(ctx, f.id, f.revision, by)
	default:
		c := pkgsource.Credential{Kind: f.credential, Username: f.basicUser}
		if c.Secret, err = readValue(f, std.Stdin); err != nil {
			std.line.say(did.Refused)
			return err
		}
		defer clear(c.Secret)
		got, err = svc.SetCredential(ctx, f.id, f.revision, c, by)
	}
	if err != nil {
		return err
	}
	printSource(std.Stdout, got)
	return nil
}
