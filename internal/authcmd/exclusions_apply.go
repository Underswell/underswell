package authcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"underswell/internal/did"

	"underswell/internal/exclusions"
	"underswell/internal/storage"
)

// runExclusions checks that the account is the first account, before anything is read or stored, then applies the change, the way
// host, and prints the exclusions as stored after it; a list is the first account's too.
func runExclusions(ctx context.Context, cmd string, f exclusionFlags, out io.Writer, svc exclusions.Service, accounts accountStore, lines ...*hostLine) error {
	var got exclusions.Setting
	id, err := accounts.OwnerAccount(ctx, f.o.Username)
	if err != nil {
		return err
	}
	if cmd == "exclusions-list" {
		if got, err = svc.Current(ctx, f.project); err == nil {
			printExclusions(out, got)
		}
		return err
	}
	by := exclusions.Actor{AccountID: id, Via: "host", Owner: true}
	switch cmd {
	case "exclusions-add":
		got, err = svc.Add(ctx, f.project, f.names, f.reason, by)
	case "exclusions-remove":
		got, err = svc.Remove(ctx, f.project, f.names, f.reason, by)
	default:
		got, err = svc.Clear(ctx, f.project, f.reason, by)
	}
	if errors.Is(err, storage.ErrExclusionsMoved) && !strings.Contains(err.Error(), "owner account") {
		err = fmt.Errorf("%w; run the command again", err)
	}
	if err == nil {
		if !got.Changed {
			for _, l := range lines {
				l.say(did.Already)
			}
		}
		printExclusions(out, got)
	}
	return err
}

// printExclusions is one line: the project, the revision (none when nothing is stored), the names and the reason quoted last.
func printExclusions(w io.Writer, s exclusions.Setting) {
	rev, names, at := "none", "none", ""
	if s.ID != 0 {
		rev, at = fmt.Sprint(s.ID), " set "+s.StoredAt.UTC().Format(time.RFC3339)
	}
	if len(s.Packages) > 0 {
		names = strings.Join(s.Packages, " ")
	}
	fmt.Fprintf(w, "%s revision %s excluded %s%s reason %q%s", s.Project, rev, names, at, s.Reason, nl)
}
