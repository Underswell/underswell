// Package evidence builds the identity of a ledger entry. Identity is the
// content digest plus a revision (AGENTS.md). This package is the only
// constructor of the digest; the revision is assigned by the database when the
// entry is appended, because it depends on what the ledger already holds.
package evidence

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Entry is one piece of evidence ready to be appended.
//
// Digest is "sha256:" plus the hex SHA-256 of:
//
//	"uw-evidence-v1\n"
//	8-byte big-endian length, then Kind
//	8-byte big-endian length, then Subject
//	8-byte big-endian length, then Payload (canonical JSON)
//
// Canonical JSON is the payload decoded and re-encoded with object keys in
// sorted order, no insignificant whitespace, no HTML escaping, and numbers kept
// with their exact original text.
type Entry struct {
	Kind    string
	Subject string
	Payload []byte
	Digest  string
}

// NewEntry validates the fields, canonicalizes the payload and computes the
// digest.
func NewEntry(kind, subject string, payload []byte) (Entry, error) {
	if err := checkLabel("kind", kind); err != nil {
		return Entry{}, err
	}
	if err := checkLabel("subject", subject); err != nil {
		return Entry{}, err
	}
	canonical, err := canonicalJSON(payload)
	if err != nil {
		return Entry{}, err
	}
	h := sha256.New()
	h.Write([]byte("uw-evidence-v1\n"))
	for _, field := range [][]byte{[]byte(kind), []byte(subject), canonical} {
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(field)))
		h.Write(length[:])
		h.Write(field)
	}
	return Entry{
		Kind:    kind,
		Subject: subject,
		Payload: canonical,
		Digest:  "sha256:" + hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func checkLabel(name, value string) error {
	if value == "" {
		return fmt.Errorf("evidence %s is empty", name)
	}
	if strings.ContainsRune(value, 0) {
		return fmt.Errorf("evidence %s contains a NUL byte", name)
	}
	return nil
}

func canonicalJSON(payload []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, fmt.Errorf("evidence payload is not valid JSON: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("evidence payload has data after the first JSON value")
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil { // map keys are sorted by encoding/json
		return nil, fmt.Errorf("canonicalize evidence payload: %w", err)
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}
