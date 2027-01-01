// Package installcli is the host command of the simple installation: the binary a person runs as
// "underswell" on a Linux PC with rootless Docker.
//
//	underswell up | down | status | enroll
//	underswell wizard
//	underswell project add [NAME] FOLDER
//	underswell project deliver | sync
//	underswell project exclude [--project NAME] PACKAGE... | --remove PACKAGE... | --clear
//	underswell project exclusions [--project NAME]
//	underswell login claude|codex|opencode|copilot
//	underswell version
//
// It runs docker and git as external commands behind Runner. It holds no secret and writes none to
// the host: the secrets live only in a Docker volume.
package installcli

import "io"

// Exit codes of the command.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// newline is the line end; the package writes no escape sequence.
const newline = string(rune(10))

// IO is the command's two output streams.
type IO struct{ Stdout, Stderr io.Writer }
