package pkgsource

import (
	"errors"
	"regexp"
	"unicode"
	"unicode/utf8"
)

// Credential is a source's credential: none, basic (a username and a password) or token (design 5.1). Its value is
// written once to the source's file and read back only by the preparation. No method prints, logs or marshals the
// value: String, GoString, Format and LogValue name the kind (and a basic username) only, and MarshalJSON refuses.
type Credential struct {
	Kind     string // none, basic or token
	Username string // basic only; not secret
	Secret   []byte // the password or the token
	// Revision is the revision of the source that the file form was written for; a value the owner gives carries none
	// (0), and a file is read only when it carries the revision the database holds.
	Revision int64
}

// usernameForm: printable ASCII without a space or a colon (basic authentication joins user:password).
var usernameForm = regexp.MustCompile("^[!-9;-~]{1,256}$")

// Check refuses a credential the preparation could not render, or that the redactor could not hide (a value under
// 4 bytes would hide ordinary text).
func (c Credential) Check() error {
	switch c.Kind {
	case "none":
		if c.Username != "" || len(c.Secret) != 0 {
			return errors.New("credential: none carries no username and no value")
		}
		return nil
	case "basic":
		if !usernameForm.MatchString(c.Username) {
			return errors.New("credential: a basic username is printable ASCII without a space or a colon")
		}
	case "token":
		if c.Username != "" {
			return errors.New("credential: a token has no username")
		}
	default:
		return errors.New("credential: kind none, basic or token")
	}
	return checkSecret(c.Secret)
}

// checkSecret takes 4 to 4096 bytes of UTF-8 without a control character. Its messages never hold the value.
func checkSecret(b []byte) error {
	switch {
	case len(b) < 4 || len(b) > 4096:
		return errors.New("credential: the value has 4 to 4096 bytes")
	case !utf8.Valid(b):
		return errors.New("credential: the value is not UTF-8")
	}
	for _, r := range string(b) {
		if unicode.IsControl(r) {
			return errors.New("credential: the value holds a control character")
		}
	}
	return nil
}
