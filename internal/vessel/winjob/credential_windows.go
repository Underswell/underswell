package winjob

import (
	"encoding/json"
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

type jobCredential struct {
	User     string
	SID      string
	Password []uint16
}

// ReadJobToken reads a protected JSON credential file and returns a primary
// token for expectedSID. The raw file bytes are cleared before returning.
// The caller owns and must close a returned token.
func ReadJobToken(path, expectedSID string) (windows.Token, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		clear(raw)
		return 0, err
	}
	return jobTokenFromCredential(raw, expectedSID)
}

// jobTokenFromCredential decodes a JSON credential and logs it on. It
// consumes raw and the decoded password, clearing both on every return.
func jobTokenFromCredential(raw []byte, expectedSID string) (windows.Token, error) {
	defer clear(raw)
	var cred jobCredential
	defer func() { clear(cred.Password) }()
	if err := json.Unmarshal(raw, &cred); err != nil {
		return 0, errors.New("winjob: invalid credential JSON")
	}
	if cred.User == "" || cred.SID == "" {
		return 0, errors.New("winjob: credential missing user or SID")
	}
	if cred.SID != expectedSID {
		return 0, errors.New("winjob: credential SID mismatch")
	}
	return LogonJobToken(cred.User, cred.Password, expectedSID)
}
