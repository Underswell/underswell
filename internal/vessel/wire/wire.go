// Package wire is the UW Vessel protocol (protocol 1): the messages between the runner and the
// server's runner listener, their exact-bytes digests and their checks. A message is JSON whose
// keys are the Go field names; a decode refuses an unknown key and trailing data.
package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Protocol is the one protocol number; a request with another is refused.
const Protocol = 1

// PathPrefix is the prefix of every runner route.
const PathPrefix = "/vessel/v1/"

// Caps of protocol 1: each stream's log head, all artifacts of one result, one input, one inline file
// input, and the longest claim wait the server holds.
const (
	MaxLogBytes       = 1 << 20
	MaxArtifactBytes  = 8 << 20
	MaxInputBytes     = 32 << 20
	MaxFileInputBytes = 1 << 20
	MaxWaitSeconds    = 25
)

// Sum is the lower-case hex sha256 of b.
func Sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Encode is the message as JSON.
func Encode(v any) ([]byte, error) { return json.Marshal(v) }

// Decode reads exactly one JSON value into v, refusing an unknown key and anything after the value.
func Decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("vessel: bad message: %w", err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errors.New("vessel: bad message: data after the value")
	}
	return nil
}
