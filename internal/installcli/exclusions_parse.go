package installcli

import (
	"errors"
	"strings"
	"unicode"
)

// underswell project exclude [--project NAME] [--reason TEXT] PACKAGE..., with --remove to put packages back and
// --clear to put every package back, and underswell project exclusions [--project NAME] to list. A name is checked in
// full by the one-shot container's service; only its form is checked here.

const exclusionsUsage = "project takes: exclude [--project NAME] [--reason TEXT] PACKAGE... | --remove PACKAGE... | --clear, or exclusions [--project NAME]"

// parseExclusions reads the arguments after project exclude or project exclusions: Project is the NAME or empty (the
// registered project), Flag is --remove, --clear or empty, Packages the names joined by a space, Value the reason.
func parseExclusions(name string, rest []string) (Command, error) {
	c := Command{Name: "project " + name}
	var names []string
	for i := 0; i < len(rest); i++ {
		switch a := rest[i]; {
		case (a == "--project" || a == "--reason") && i+1 < len(rest) && rest[i+1] != "" && !strings.HasPrefix(rest[i+1], "--"):
			if a == "--project" && c.Project != "" || a == "--reason" && c.Value != "" {
				return Command{}, errors.New(a + " is given once")
			}
			if a == "--project" {
				c.Project = rest[i+1]
			} else {
				c.Value = rest[i+1]
			}
			i++
		case (a == "--remove" || a == "--clear") && name == "exclude" && c.Flag == "":
			c.Flag = a
		case strings.HasPrefix(a, "-") || strings.IndexFunc(a, unicode.IsSpace) >= 0 || a == "" || name == "exclusions":
			return Command{}, errors.New(exclusionsUsage)
		default:
			names = append(names, a)
		}
	}
	c.Packages = strings.Join(names, " ")
	if name == "exclude" && (c.Flag == "--clear") != (len(names) == 0) {
		return Command{}, errors.New(exclusionsUsage)
	}
	if name == "exclusions" && c.Value != "" {
		return Command{}, errors.New(exclusionsUsage)
	}
	return c, nil
}
