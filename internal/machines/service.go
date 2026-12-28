package machines

import (
	"context"
	"errors"
	"log/slog"
	"path"
	"regexp"
	"strings"
	"time"

	"underswell/internal/openimage"
)

// Service is what the console does with the machines. Visit enters one (openimage.Docker.Enter); Prepare makes the
// helper image, the first time in some minutes.
type Service struct {
	Store    *Store
	Visit    func(context.Context, openimage.Ask) openimage.Entered
	Prepare  func(context.Context) error
	Projects func(context.Context) (map[string][]openimage.Image, error)
	Hold     func(context.Context) (func(), error) // the machines' lock (openimage.Docker.Hold)
	// openimage.Docker.KeyCopies
	KeyCopies func(ctx context.Context, address string, keep map[string][]openimage.Image) ([]string, bool, error)
	Now       func() time.Time
	Log       *slog.Logger
}

var (
	ErrInput       = errors.New("the name, the address (USER@HOST or USER@HOST:PORT) or the key file's path cannot be used")
	ErrNoAnswer    = errors.New("no-answer")
	ErrHelper      = errors.New("this server could not use the key file, or could not start its helper")
	ErrLogin       = errors.New("the login did not succeed")
	ErrFingerprint = errors.New("the machine has another fingerprint")
)

var machineName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

// here is the name of the server's own row.
const here = "here"

func usable(address, key string) bool {
	user, host, _ := openimage.SplitAddress(address) // the port has a length of its own
	return openimage.CheckOn(address) == nil && !strings.HasPrefix(address, "-") && !strings.Contains(address, "@-") &&
		path.IsAbs(key) && len(user+"@"+host) <= 200 && len(key) <= 300 && !strings.ContainsAny(key, "\x00\r\n")
}

// visit makes the helper image if it has to and enters the machine; what stops it becomes one of the errors above.
func (s *Service) visit(ctx context.Context, a openimage.Ask) (openimage.Entered, error) {
	if err := s.Prepare(ctx); err != nil {
		s.Log.Error("machines: the helper image", "error", err.Error())
		return openimage.Entered{}, ErrHelper
	}
	r := s.Visit(ctx, a)
	if r.Left != nil {
		s.Log.Warn("machines: the helper's container may be left", "error", r.Left.Error())
	}
	switch r.Outcome {
	case openimage.Connected, openimage.Incomplete:
		return r, nil
	case openimage.NoAnswer:
		return r, ErrNoAnswer
	case openimage.LoginFailed:
		return r, ErrLogin
	case openimage.OtherFingerprint:
		return r, ErrFingerprint
	}
	if r.Err != nil {
		s.Log.Error("machines: the helper", "key", a.Key, "error", r.Err.Error())
	}
	return r, ErrHelper
}
