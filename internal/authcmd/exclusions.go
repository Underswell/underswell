package authcmd

import (
	"context"

	"underswell/internal/did"
	"underswell/internal/exclusions"
)

// exclusionsCmd parses, opens the ports (the uw_auth lookup of the first account too) and runs an exclusions command on exclusions.Service, the API's one apply.
func exclusionsCmd(ctx context.Context, args []string, std IO, fail func(int, string, ...any) int) int {
	f, err := parseExclusions(args[0], args[1:])
	if err != nil {
		return fail(2, "%s: %v%s%s", args[0], err, nl, usage)
	}
	if std.Exclusions == nil {
		return fail(1, "internal error: no exclusions opener")
	}
	svc, accounts, closePorts, err := std.Exclusions(ctx, f.o, f.dir)
	if err != nil {
		return fail(1, "%v", err)
	}
	if exclusions.ValidProject(f.project) {
		std.line.about(did.Thing{Kind: did.ProjectThing, Name: f.project})
	} else {
		std.line.say(did.Refused)
	}
	// The line goes through the same pool as the account's look-up; without it nothing runs.
	if acts, ok := accounts.(hostRecorder); ok && std.line != nil {
		if err := std.line.begin(ctx, acts.Acts()); err != nil {
			closePorts()
			return fail(1, "%v", err)
		}
		std.line.closers = append(std.line.closers, closePorts)
	} else {
		defer closePorts()
	}
	if err := runExclusions(ctx, args[0], f, std.Stdout, svc, accounts, std.line); err != nil {
		std.line.failed(err)
		return fail(1, "%s: %v", args[0], err)
	}
	return 0
}
