package deliver

// ancestor reports whether commit a is b or an ancestor of b in the folder.
func (d driver) ancestor(a, b string) bool {
	res, err := d.folder.run("", "merge-base", "--is-ancestor", a, b)
	return err == nil && res.exit == 0
}

// obstacle is the state that forbids touching the work tree, or empty: tracked files changed or
// staged (untracked files are not an obstacle: read-tree refuses to overwrite one), or a filter
// program in the folder's configuration, included files too. A checkout would run that program;
// this container never does.
func (d driver) obstacle() (string, error) {
	status, err := step(d.folder, "read the status", "status", "--porcelain", "--untracked-files=no", "--ignore-submodules=all")
	if err != nil {
		return "", err
	}
	if status.out != "" {
		return Dirty, nil
	}
	filters, err := d.folder.run("", "config", "--local", "--includes", "--get-regexp", "^filter[.]")
	if err != nil {
		return "", err
	}
	if filters.exit == 0 || filters.out != "" {
		return Filters, nil
	}
	return "", nil
}
