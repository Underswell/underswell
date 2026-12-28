package authcmd

import (
	"context"

	"underswell/internal/pkgsource"
	"underswell/internal/storage"
)

// sourceStore is what the sources commands need of the uw_auth store (storage.AuthStore).
type sourceStore interface {
	pkgsource.Store
	AccountByUsername(ctx context.Context, username string) (storage.Account, error)
}

// sourcesCmd parses, opens the store and runs a sources command on pkgsource.Service, the API's one apply, with
// the credential files in --secrets-dir (the source-secrets volume). Nothing it prints holds a credential's value.
func sourcesCmd(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	f, err := parseSources(args[0], args[1:])
	if err != nil {
		return fail(2, "%s: %v%s%s", args[0], err, nl, usage)
	}
	store, closeStore, err := open(ctx, f.o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	if err := runSources(ctx, args[0], f, std, store, pkgsource.Dir{Path: f.dir}); err != nil {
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
	a, err := store.AccountByUsername(ctx, f.o.Username)
	if err != nil {
		return err
	}
	by := pkgsource.Actor{AccountID: a.ID, Via: "host"}
	if f.caFile != "" {
		if f.src.CA, err = readSmall(f.caFile, 65536, "the CA file"); err != nil {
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
