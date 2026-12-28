package authcmd

import (
	"context"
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
	defer closePorts()
	if err := runExclusions(ctx, args[0], f, std.Stdout, svc, accounts); err != nil {
		return fail(1, "%s: %v", args[0], err)
	}
	return 0
}
