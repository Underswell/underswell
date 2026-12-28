package server

import (
	"fmt"
	"os"
	"strings"

	"underswell/internal/storage"
)

// conn reads one login's password file (one file per role).
func (o Options) conn(role, file string) (storage.Conn, error) {
	pw, err := os.ReadFile(file)
	if err != nil {
		return storage.Conn{}, fmt.Errorf("%s password file: %w", role, err)
	}
	defer clear(pw)
	return storage.Conn{Host: o.PGHost, Port: o.PGPort, Database: o.PGDatabase, User: role, Password: strings.TrimSpace(string(pw))}, nil
}
