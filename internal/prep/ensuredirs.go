package prep

// EnsureDirs makes each of dirs, paths under out, exist as a directory of mode 0755 (set by chmod, whatever the umask), as a
// recipe that fetched nothing leaves none of them (cargo vendor with no crate, go mod download with no module): the sandbox
// mounts them by volume subpath. It runs after Finish, so that no link of the recipe is left. Every entry is checked
// (CheckDirs) before any directory is made. It walks with openTree: no component, the root out included, is ever followed as
// a link, and each is opened relative to the directory before it, so that a change made meanwhile to a name is not followed.
// A component that exists and is no directory is an error; what exists stays as it is.
func EnsureDirs(out string, dirs []string) error {
	if err := CheckDirs(dirs, nil, nil); err != nil {
		return err
	}
	for _, d := range dirs {
		t, err := openTree(out, d, true)
		if err != nil {
			return err
		}
		t.Close()
	}
	return nil
}

// CheckNoLinks refuses a cache whose directory rel (a clean relative path under out) is reached through a link or a file: the
// same walk as EnsureDirs (openTree), without making anything. A component that does not exist ends the check.
func CheckNoLinks(out, rel string) error {
	if err := CheckDirs([]string{rel}, nil, nil); err != nil {
		return err
	}
	t, err := openTree(out, rel, false)
	closeTree(t)
	return err
}
