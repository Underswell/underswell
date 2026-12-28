package runner

import (
	"context"
	"errors"
	"net"
	"os"
	"os/user"
	"strconv"
	"strings"
)

// MacHost is what the macOS preflight reads; a nil field reads the real machine.
type MacHost struct {
	Command  func(name string, args ...string) ([]byte, error)
	Lookup   func(ctx context.Context, name string) ([]string, error)
	ReadFile func(path string) ([]byte, error)
	Account  func(name string) (uid uint32, found bool, err error)
	Euid     func() int
	Uid      func() int
}

func (h MacHost) command(name string, args ...string) ([]byte, error) {
	if h.Command != nil {
		return h.Command(name, args...)
	}
	return workspaceACLCommand(name, args...)
}

func (h MacHost) lookup(ctx context.Context, name string) ([]string, error) {
	if h.Lookup != nil {
		return h.Lookup(ctx, name)
	}
	return net.DefaultResolver.LookupHost(ctx, name)
}

func (h MacHost) readFile(path string) ([]byte, error) {
	if h.ReadFile != nil {
		return h.ReadFile(path)
	}
	return os.ReadFile(path)
}

// account answers one lookup: found with its UID; not found with no error, which only the database saying the user
// is unknown gives; or an error (lookup failed, UID not a number). An error is never an absent account.
func (h MacHost) account(name string) (uint32, bool, error) {
	if h.Account != nil {
		return h.Account(name)
	}
	u, err := user.Lookup(name)
	var unknown user.UnknownUserError
	if errors.As(err, &unknown) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	id, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return 0, false, err
	}
	return uint32(id), true, nil
}

func (h MacHost) uid() int  { return idOr(h.Uid, os.Getuid) }
func (h MacHost) euid() int { return idOr(h.Euid, os.Geteuid) }

func idOr(set, real func() int) int {
	if set != nil {
		return set()
	}
	return real()
}

// authenticatedRootEnabled reads the answer of csrutil authenticated-root status: exactly one status line,
// and it says enabled. Two status lines, or any other answer on the status line, are not enabled.
func authenticatedRootEnabled(out []byte) bool {
	const status = "Authenticated Root status:"
	n, enabled := 0, false
	for line := range strings.Lines(string(out)) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, status) {
			n, enabled = n+1, line == status+" enabled"
		}
	}
	return n == 1 && enabled
}
