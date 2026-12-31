package authcmd

import (
	"context"
	"encoding/hex"
	"flag"
	"io"
	"regexp"
	"time"

	"underswell/internal/did"
)

// UW Vessel C1 V7: the runner registrations. No secret crosses: register-runner-token takes only
// the digest the runner machine printed.
var runnerCommands = map[string]bool{"register-runner": true, "register-runner-token": true, "revoke-runner-token": true, "retire-runner": true, "list-runners": true}

// nl is a line feed.
var nl = string(rune(10))

var (
	runnerID   = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
	runnerName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")
	digestHex  = regexp.MustCompile("^[0-9a-f]{64}$")
)

// runnerCmd parses the subcommand's flags, opens the store and runs it.
func runnerCmd(ctx context.Context, args []string, std IO, open Opener, fail func(int, string, ...any) int) int {
	o := Options{}
	var name, runner, id, digest string
	ttl := 168 * time.Hour
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&name, "name", "", "")
	fs.StringVar(&runner, "runner", "", "")
	fs.StringVar(&id, "id", "", "")
	fs.StringVar(&digest, "digest", "", "")
	fs.DurationVar(&ttl, "ttl", ttl, "")
	fs.StringVar(&o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&o.PGDatabase, "pg-database", "underswell", "")
	fs.StringVar(&o.PGPasswordFile, "pg-password-file", "", "")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
		return fail(2, "unknown flag, bad flag value or extra argument%s%s", nl, usage)
	}
	want := map[string]bool{
		"register-runner":       runnerName.MatchString(name) && runner == "" && id == "" && digest == "",
		"register-runner-token": name == "" && runnerID.MatchString(runner) && tokenID.MatchString(id) && digestHex.MatchString(digest),
		"revoke-runner-token":   name == "" && runner == "" && tokenID.MatchString(id) && digest == "",
		"retire-runner":         name == "" && runnerID.MatchString(runner) && id == "" && digest == "",
		"list-runners":          name == "" && runner == "" && id == "" && digest == "",
	}
	if !want[args[0]] {
		return fail(2, "%s: wrong or missing flags (--name NAME, --runner RUNNER-UUID, --id 16 hex, --digest 64 hex)%s%s", args[0], nl, usage)
	}
	switch args[0] {
	case "register-runner":
		std.line.about(did.Thing{Kind: did.RunnerThing, Name: name})
	case "retire-runner":
		std.line.about(did.Thing{Kind: did.RunnerThing, ID: runner})
	default:
		std.line.about(did.Thing{Kind: did.TokenThing, ID: id})
	}
	store, closeStore, err := open(ctx, o)
	if err != nil {
		return fail(1, "%v", err)
	}
	defer closeStore()
	sum, _ := hex.DecodeString(digest)
	if err := runRunner(ctx, args[0], store, std, name, runner, id, sum, ttl); err != nil {
		return fail(1, "%v", err)
	}
	return 0
}
