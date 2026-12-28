package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
)

// KeySize is the length of the TOTP encryption key: AES-256.
const KeySize = 32

// ErrSealed is every failure to open a sealed record: wrong key, tampered bytes or a record
// moved to another account. It carries no detail.
var ErrSealed = errors.New("sealed record not accepted")

// LoadKeyFile reads the TOTP encryption key: a file of exactly 32 bytes, outside the repository (a
// Docker secret in production; a random file in t.TempDir() in tests, 44f). The errors name the
// path and the size, never the content.
func LoadKeyFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open the TOTP key file %s: %w", path, err)
	}
	defer f.Close()
	key := make([]byte, KeySize+1)
	n, err := io.ReadFull(f, key)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read the TOTP key file %s: %w", path, err)
	}
	if n != KeySize {
		return nil, fmt.Errorf("the TOTP key file %s must hold exactly %d bytes", path, KeySize)
	}
	return key[:KeySize], nil
}

// Sealer encrypts TOTP secrets at rest with AES-256-GCM, a random nonce per record and the account
// id as additional data. A sealed record is nonce || ciphertext.
type Sealer struct{ aead cipher.AEAD }

// NewSealer takes a 32-byte key.
func NewSealer(key []byte) (*Sealer, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("the TOTP key must be %d bytes", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("TOTP key: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("TOTP key: %w", err)
	}
	return &Sealer{aead: aead}, nil
}

// Seal encrypts secret for one account.
func (s *Sealer) Seal(accountID string, secret []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}
	return s.aead.Seal(nonce, nonce, secret, []byte(accountID)), nil
}

// Open decrypts a record sealed for accountID, or fails closed with ErrSealed.
func (s *Sealer) Open(accountID string, sealed []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n+s.aead.Overhead() {
		return nil, ErrSealed
	}
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], []byte(accountID))
	if err != nil {
		return nil, ErrSealed
	}
	return plain, nil
}
