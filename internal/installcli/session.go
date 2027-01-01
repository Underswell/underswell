package installcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// Session is what the last login of one provider found: the identity image it built and
// whether the vendor's own status check passed in it. It holds no secret: the credential is
// only in the session volume, which this command never reads.
type Session struct {
	Provider string // claude, codex, opencode or copilot
	Image    string // the identity image, name@sha256:digest of this machine's build
	Proxy    string // opencode only: the proxy image this machine built, name@sha256:digest
	Checked  string // when the status check ran, RFC 3339 in UTC
	Usable   bool   // the vendor's status check exited 0
	Mark     string `json:",omitempty"` // copilot only: the mark of the token this login put in the volume
}

// loginRecord names the login record of a provider's slot: the provider's name for slot 1, name-N for
// slot N (lanes delivery B).
func loginRecord(name string, slot int) string {
	if slot <= 1 {
		return name
	}
	return name + "-" + strconv.Itoa(slot)
}

// sessionFile is the record of one provider in the state directory.
func sessionFile(dir, name string) string { return filepath.Join(dir, "login-"+name+".json") }

// markPattern is the form of a Copilot login's mark: 32 characters, not secret.
var markPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Check refuses a record this command would not have written.
func (s Session) Check() error {
	p := providerNamed(s.Provider)
	if s.Provider != copilotVendor.Name && s.Mark != "" {
		return errors.New("this provider's record has no mark")
	}
	if p.Name == "" {
		return fmt.Errorf("%q is not a provider", s.Provider)
	}
	if len(p.Allowlist) > 0 && !imagePattern.MatchString(s.Proxy) {
		return errors.New("the proxy image is not name@sha256:digest")
	}
	if len(p.Allowlist) == 0 && s.Proxy != "" {
		return errors.New("this provider's record names no proxy image")
	}
	if p.Name == copilotVendor.Name && !markPattern.MatchString(s.Mark) {
		return errors.New("the mark is not 32 characters of a login")
	}
	if !imagePattern.MatchString(s.Image) {
		return errors.New("the identity image is not name@sha256:digest")
	}
	if _, err := time.Parse(time.RFC3339, s.Checked); err != nil {
		return errors.New("the time of the check is not RFC 3339")
	}
	return nil
}

// LoadSession reads the record of the provider name in dir. No record is (zero, false, nil).
func LoadSession(dir, name string) (Session, bool, error) { return loadSession(dir, name, 0) }

// loadSession reads the record of the provider's slot (0 or 1 is slot 1), login-NAME-N.json for slot N.
func loadSession(dir, name string, slot int) (Session, bool, error) {
	file := sessionFile(dir, loginRecord(name, slot))
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	var s Session
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Session{}, false, fmt.Errorf("the login record %s: %w", file, err)
	}
	if err := s.Check(); err != nil || s.Provider != name {
		return Session{}, false, fmt.Errorf("the login record %s is not one this command wrote; remove it and log in again", file)
	}
	return s, true, nil
}
