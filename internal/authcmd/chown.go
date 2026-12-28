package authcmd

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
)

// ChownToUser gives an open file to the named user and that user's primary group. uw-auth runs it
// as root on the host; it is IO.Chown in the real binary.
func ChownToUser(f *os.File, name string) error {
	u, err := user.Lookup(name)
	if err != nil {
		return fmt.Errorf("look up user %s: %w", name, err)
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return fmt.Errorf("user %s: uid %q", name, u.Uid)
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return fmt.Errorf("user %s: gid %q", name, u.Gid)
	}
	return f.Chown(uid, gid)
}
