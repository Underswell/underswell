package installcli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"underswell/internal/auth"
	"underswell/internal/openimage"
)

// Command is one parsed command line. Name is the command's full name, such as "up" or
// "project add"; the other fields are set only for the commands that take them.
type Command struct {
	Name     string
	Project  string // project add: the NAME, empty when only the folder was given
	Folder   string // project add: the FOLDER; console: the bundle's DIR
	Provider string // login: claude, codex, opencode or copilot
	Slot     int    // login: the execution slot given by --slot; 0 (none given) is slot 1 (lanes B)
	Value    string // project say: the words; profile and port: the value to record, empty to show the recorded one; upgrade: the VERSION; console: the DIGEST or default; sources and images: the subcommand
	Flag     string // upgrade: --check; rollback: --broken or --after-landing; project exclude: --remove or --clear
	Packages string // project exclude: the package names, one space between them
	Real     bool   // project add --open: --real-services

	On, Key, KnownHosts string // project add --open: --on USER@HOST[:PORT] --key FILE --known-hosts FILE
}

var usageLines = []string{
	"usage: underswell up | down | status | enroll",
	"       underswell wizard",
	"       underswell password-link [--user NAME]  (a link to choose a new password; default: the first account)",
	"       underswell project add [--open [--real-services]] [NAME] FOLDER",
	"         [--on NAME | --on USER@HOST[:PORT] --key FILE --known-hosts FILE]  (--open: the commands run there by ssh)",
	"       underswell project run|stop|open|status NAME",
	"       underswell project run NAME --clean-data|--before  (open: start without the kept data, or the former version)",
	"       underswell project say NAME \"WORDS\"",
	"         (open mode: the job of a project is a container of its own and takes no execution slot of the server)",
	"       underswell project deliver | sync",
	"       underswell project exclude [--project NAME] [--reason TEXT] PACKAGE... | --remove PACKAGE... | --clear",
	"       underswell project exclusions [--project NAME]",
	"       underswell login claude|codex|opencode|copilot [--slot 2]",
	"       underswell profile [NAME|none] | port [PORT]",
	"       underswell limits [KEY=VALUE,...|default]",
	"       underswell console [DIR sha256:DIGEST|default]",
	"       underswell upgrade [--check] VERSION | upgrade | rollback [--broken|--after-landing]",
	"       underswell sources list | add|set|remove|credential --FLAG [VALUE] ...",
	"       underswell images list | gc [--apply] [--volumes] | pin ECOSYSTEM VERSION | pinned on|off | deny DIGEST | untrust HOST | trust HOST --untrusted-publisher|--insecure-transport [--reason TEXT]",
	"       underswell version",
}

func printUsage(w io.Writer) {
	for _, line := range usageLines {
		fmt.Fprintln(w, line)
	}
}

// Parse reads the arguments after the program name. Every error is a usage error.
func Parse(args []string) (Command, error) {
	if len(args) == 0 {
		return Command{}, errors.New("no command given")
	}
	name, rest, slot := args[0], args[1:], 0
	switch name {
	case "help", "-h", "--help":
		return Command{Name: "help"}, nil
	case "up", "down", "wizard", "status", "enroll", "version":
		if len(rest) != 0 {
			return Command{}, fmt.Errorf("%s takes no argument", name)
		}
		return Command{Name: name}, nil
	case "password-link":
		switch {
		case len(rest) == 0:
			return Command{Name: name}, nil
		case len(rest) == 2 && rest[0] == "--user" && auth.ValidateUsername(rest[1]) == nil:
			return Command{Name: name, Value: rest[1]}, nil
		}
		return Command{}, errors.New("password-link takes --user NAME, a name of the console, or nothing")
	case "login":
		if len(rest) == 3 && rest[1] == "--slot" && (rest[2] == "1" || rest[2] == "2") {
			rest, slot = rest[:1], int(rest[2][0]-'0')
		}
		if len(rest) != 1 || providerNamed(rest[0]).Name == "" {
			return Command{}, errors.New("login takes one provider, claude, codex, opencode or copilot, and --slot 1 or 2 or nothing")
		}
		return Command{Name: name, Provider: rest[0], Slot: slot}, nil
	case "project":
		return parseProject(rest)
	case "console":
		return parseConsole(rest)
	case "sources":
		return parseSources(rest)
	case "images":
		return parseTrust(rest)
	case "upgrade", "rollback":
		return parseUpgrade(name, rest)
	case "profile", "port", "limits":
		if len(rest) > 1 {
			return Command{}, fmt.Errorf("%s takes one value or none", name)
		}
		c := Command{Name: name}
		if len(rest) == 1 {
			c.Value = rest[0]
		}
		return c, nil
	}
	return Command{}, fmt.Errorf("unknown command %q", name)
}

func parseProject(rest []string) (Command, error) {
	switch {
	case len(rest) == 1 && (rest[0] == "deliver" || rest[0] == "sync"):
		return Command{Name: "project " + rest[0]}, nil
	case len(rest) > 0 && (rest[0] == "exclude" || rest[0] == "exclusions"):
		return parseExclusions(rest[0], rest[1:])
	case len(rest) == 3 && rest[0] == "run" && slices.Contains([]string{"--clean-data", "--before"}, rest[2]):
		return Command{Name: "project run", Project: rest[1], Flag: rest[2]}, nil
	case len(rest) == 2 && slices.Contains([]string{"run", "stop", "open", "status"}, rest[0]):
		return Command{Name: "project " + rest[0], Project: rest[1]}, nil
	case len(rest) >= 3 && rest[0] == "say":
		return Command{Name: "project say", Project: rest[1], Value: strings.Join(rest[2:], " ")}, nil
	case len(rest) >= 3 && rest[0] == "add" && rest[1] == "--open":
		c, args := Command{Name: "project add", Flag: "--open"}, rest[2:]
		on := map[string]*string{"--on": &c.On, "--key": &c.Key, "--known-hosts": &c.KnownHosts}
		var plain []string
		for i := 0; i < len(args); i++ {
			if to := on[args[i]]; to != nil && *to == "" && i+1 < len(args) {
				i++
				*to = args[i]
			} else if args[i] == "--real-services" && !c.Real {
				c.Real = true
			} else if strings.HasPrefix(args[i], "--") {
				plain = nil
				break
			} else {
				plain = append(plain, args[i])
			}
		}
		args = plain
		if c.On != "" && !strings.Contains(c.On, "@") { // a machine of the console, by its name
			if c.Key+c.KnownHosts != "" {
				return Command{}, errors.New("--on NAME takes neither --key nor --known-hosts: the machine's record has them")
			}
		} else if c.On+c.Key+c.KnownHosts != "" {
			if c.On == "" || c.Key == "" || c.KnownHosts == "" {
				return Command{}, errors.New("--on, --key and --known-hosts go together")
			}
			if err := openimage.CheckOn(c.On); err != nil {
				return Command{}, err
			}
			c.On = openimage.CanonicalAddress(c.On) // one machine, one spelling
		}
		if len(args) == 2 {
			c.Project, args = args[0], args[1:]
		}
		if len(args) == 1 {
			c.Folder = args[0]
			return c, nil
		}
	case len(rest) == 2 && rest[0] == "add":
		return Command{Name: "project add", Folder: rest[1]}, nil
	case len(rest) == 3 && rest[0] == "add":
		return Command{Name: "project add", Project: rest[1], Folder: rest[2]}, nil
	}
	return Command{}, errors.New("project takes: add [--open] [NAME] FOLDER, run, stop, open or status NAME, say NAME WORDS, deliver, sync, exclude or exclusions")
}

// parseConsole reads console DIR DIGEST, console default and console alone.
func parseConsole(rest []string) (Command, error) {
	switch {
	case len(rest) == 0:
		return Command{Name: "console"}, nil
	case len(rest) == 1 && rest[0] == "default":
		return Command{Name: "console", Value: "default"}, nil
	case len(rest) == 2:
		return Command{Name: "console", Folder: rest[0], Value: rest[1]}, nil
	case len(rest) == 3 && rest[0] == "release": // install.sh's own placement
		return Command{Name: "console", Flag: "release", Folder: rest[1], Value: rest[2]}, nil
	}
	return Command{}, errors.New("console takes DIR sha256:DIGEST, default, or nothing")
}

// parseUpgrade reads upgrade [--check] VERSION, upgrade (the open one, else the newest) and rollback
// [--broken|--after-landing].
func parseUpgrade(name string, rest []string) (Command, error) {
	c := Command{Name: name}
	if len(rest) > 0 && (name == "upgrade" && rest[0] == "--check" || name == "rollback" && (rest[0] == "--broken" || rest[0] == "--after-landing")) {
		c.Flag, rest = rest[0], rest[1:]
	}
	switch {
	case name == "rollback" && len(rest) == 0:
		return c, nil
	case name == "upgrade" && len(rest) == 0 && c.Flag == "":
		return c, nil
	case name == "upgrade" && len(rest) == 1 && versionPattern.MatchString(rest[0]):
		c.Value = rest[0]
		return c, nil
	}
	return Command{}, errors.New("upgrade takes [--check] VERSION (vMAJOR.MINOR.PATCH), or nothing to resume or to go to the newest; rollback takes --broken, --after-landing or nothing")
}
