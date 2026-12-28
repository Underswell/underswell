package installcli

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"

	"underswell/internal/projectname"
)

// Registration is the one project of an installation (247: one registered project).
type Registration struct {
	Name       string // the project id
	Ref        string // the full branch name, refs/heads/<branch>
	BaseCommit string // the commit the project started from, 40 hex
	Folder     string // the registered folder, an absolute path
	Open       string `json:",omitempty"` // the name of the open project's images; "": not open
}

// Volume is the project volume's name.
func (r Registration) Volume() string { return "uw-project-" + r.Name + "-repository" }

var (
	refPattern    = regexp.MustCompile("^refs/heads/[A-Za-z0-9][A-Za-z0-9._/-]*$")
	commitPattern = regexp.MustCompile("^[0-9a-f]{40}$")
)

// CheckName applies the recipe's rule for a project id.
func CheckName(name string) error { return typedRefusal("name_refused", projectname.Check(name)) }

// Check refuses a registration the command would not have written.
func (r Registration) Check() error {
	if err := CheckName(r.Name); err != nil {
		return err
	}
	if r.Open != "" {
		if err := CheckName(r.Open); err != nil {
			return err
		}
	}
	if !refPattern.MatchString(r.Ref) {
		return fmt.Errorf("%q is not a branch this build can register (letters, digits, dot, dash, underscore and slash)", r.Ref)
	}
	if !commitPattern.MatchString(r.BaseCommit) {
		return fmt.Errorf("%q is not a commit id", r.BaseCommit)
	}
	if !filepath.IsAbs(r.Folder) || filepath.Clean(r.Folder) != r.Folder {
		return typedRefusal("folder_refused", errors.New("the folder is not a clean absolute path"))
	}
	return mountable(r.Folder)
}
