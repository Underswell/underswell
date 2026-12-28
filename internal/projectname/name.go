// Package projectname is the rule for a project id, shared by the host command and the server.
package projectname

import (
	"fmt"
	"regexp"
	"strings"
)

var pattern = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$")

// reservedPrefix belongs to the volumes of this repository's own suite (recipe block 0).
const reservedPrefix = "uwtest"

// Check applies the recipe's rule for a project id.
func Check(name string) error {
	if !pattern.MatchString(name) {
		return fmt.Errorf("the project name %q is not 1 to 40 lowercase letters, digits and inner dashes", name)
	}
	if strings.HasPrefix(name, reservedPrefix) {
		return fmt.Errorf("a project name must not start with %s", reservedPrefix)
	}
	return nil
}
