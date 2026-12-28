// Package writepaths is the per-step write paths: what a product step may declare, the tool-server
// argv the engine makes of it, the parse the tool server makes of that argv, and the match the
// write tool applies to a resolved path. One package holds all four so that composition, engine and
// tool server cannot drift apart.
//
// A declaration is All ("*") alone, the whole worktree, or a list of worktree-relative exact files
// and directory prefixes ending in "/". The match is byte exact and case sensitive, and a prefix
// matches only at a "/" boundary. A refused write is containment only: the product's gates stay the
// judge.
package writepaths

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// All is the declaration of the whole worktree: it passes no flag, so the tool server writes
// anywhere in the worktree, as before write paths existed (the argv stays byte for byte).
const All = "*"

// Flag is the prefix of the one tool-server flag, repeated once per entry: --write=<path>.
const Flag = "--write="

// The bounds of a declaration (values proposed by the coder): a step lists a handful of paths, and
// an entry is a path inside a repository. 64 entries of at most 256 bytes keep the tool server's
// argv under 17 KiB, far below the kernel's limit for one argument list.
const (
	MaxEntries    = 64
	MaxEntryBytes = 256
)

// Check refuses a declaration that is not All alone or a list of valid entries.
func Check(entries []string) error {
	switch {
	case len(entries) == 0:
		return errors.New("no write paths declared (\"*\" for the whole worktree)")
	case len(entries) > MaxEntries:
		return fmt.Errorf("%d write paths, the bound is %d", len(entries), MaxEntries)
	case slices.Contains(entries, All):
		if len(entries) != 1 {
			return fmt.Errorf("%q is mixed with other write paths: %q", All, entries)
		}
		return nil
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if err := checkEntry(e); err != nil {
			return err
		}
		if seen[e] {
			return fmt.Errorf("write path %q is declared twice", e)
		}
		seen[e] = true
	}
	return nil
}

// checkEntry refuses one entry of a list: empty, too long, absolute, with a NUL or a "*", or
// with an empty, ".", ".." or ".git" component (a path the resolver never returns, so it
// could never match, or one the write tool refuses anyway).
func checkEntry(e string) error {
	switch {
	case e == "":
		return errors.New("an empty write path")
	case len(e) > MaxEntryBytes:
		return fmt.Errorf("write path of %d bytes, the bound is %d", len(e), MaxEntryBytes)
	case strings.HasPrefix(e, "/"):
		return fmt.Errorf("write path %q is absolute; it must be relative to the worktree", e)
	case strings.ContainsAny(e, "\x00*"):
		return fmt.Errorf("write path %q contains a NUL or a %q", e, All)
	}
	for _, c := range strings.Split(strings.TrimSuffix(e, "/"), "/") {
		switch c {
		case "", ".", "..", ".git":
			return fmt.Errorf("write path %q has a component %q", e, c)
		}
	}
	return nil
}

// Allows reports whether rel, a worktree-relative path the resolver returned (no link, no ".",
// no trailing "/"), is inside the declaration. No restriction (nil) and All allow every path.
func Allows(entries []string, rel string) bool {
	if len(entries) == 0 || slices.Equal(entries, []string{All}) {
		return true
	}
	for _, e := range entries {
		if strings.HasSuffix(e, "/") && strings.HasPrefix(rel, e) || rel == e {
			return true
		}
	}
	return false
}

// Argv is the tool-server flags of a declaration: none for All, one Flag per entry otherwise.
func Argv(entries []string) []string {
	if slices.Equal(entries, []string{All}) {
		return nil
	}
	var out []string
	for _, e := range entries {
		out = append(out, Flag+e)
	}
	return out
}

// Parse reads the tool server's flags back: nil (the whole worktree) for none, else the
// entries. It fails closed: an argument that is not Flag with a valid entry is refused.
func Parse(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, nil
	}
	var entries []string
	for _, a := range args {
		e, ok := strings.CutPrefix(a, Flag)
		if !ok {
			return nil, fmt.Errorf("unknown argument %q (the only flag is %s<path>)", a, Flag)
		}
		if e == All {
			return nil, fmt.Errorf("%s%s: the whole worktree passes no flag", Flag, All)
		}
		entries = append(entries, e)
	}
	if err := Check(entries); err != nil {
		return nil, err
	}
	return entries, nil
}
