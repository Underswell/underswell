package runner

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// Conn is the per-connection file state/connections/<conn>/config.json: the server instance id
// pinned at the first hello and the runner id it gave. No secret.
type Conn struct {
	ServerURL, RunnerID, ServerInstanceID string
	Protocol                              int
	TokenExpiry                           time.Time
}

func (c Config) connDir() string { return filepath.Join(c.StateDir(), "connections", c.ConnID) }

// LoadConn reads the connection file; an absent file is the zero Conn.
func (c Config) LoadConn() (Conn, error) {
	b, err := os.ReadFile(filepath.Join(c.connDir(), "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Conn{}, nil
	}
	if err != nil {
		return Conn{}, err
	}
	var k Conn
	return k, wire.Decode(b, &k)
}

// SaveConn writes the connection file atomically.
func (c Config) SaveConn(k Conn) error {
	if err := os.MkdirAll(c.connDir(), 0o700); err != nil {
		return err
	}
	b, err := wire.Encode(k)
	if err != nil {
		return err
	}
	return record.WriteAtomic(c.connDir(), "config.json", b, 0o600)
}
