package authcmd

import (
	"errors"
	"flag"
	"io"
	"regexp"
)

// uw-auth totp-on and totp-off: the optional TOTP of an account.
var totpCommands = map[string]bool{"totp-on": true, "totp-off": true}

var totpCode = regexp.MustCompile("^[0-9]{6}$")

var errTOTPFlags = errors.New("wrong or missing flags (--username NAME --totp-key-file PATH; --code 6 digits, totp-on only)")

// totpFlags parses the flags of totp-on and totp-off (args[0] is the command): the first-account
// flags, and --code for totp-on.
func totpFlags(args []string) (Options, string, error) {
	o := Options{}
	var code string
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Username, "username", "", "")
	fs.StringVar(&o.KeyFile, "totp-key-file", "", "")
	fs.StringVar(&code, "code", "", "")
	fs.StringVar(&o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&o.PGDatabase, "pg-database", "underswell", "")
	fs.StringVar(&o.PGPasswordFile, "pg-password-file", "", "")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 || o.Username == "" || o.KeyFile == "" ||
		(code != "" && (args[0] != "totp-on" || !totpCode.MatchString(code))) {
		return Options{}, "", errTOTPFlags
	}
	return o, code, nil
}
