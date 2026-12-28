package runner

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// CredentialFile is the encrypted credential that every unit loads as runner-token; only root reads
// it, through systemd.
const CredentialFile = "/etc/credstore.encrypted/uw-vessel-runner-token"

// NewToken makes a runner token in the bearer shape of internal/auth: 16 hex digits, a dot, and 32
// random bytes in unpadded base64url. The id is the part before the dot.
func NewToken() (id, token string, err error) {
	b := make([]byte, 40)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	id = hex.EncodeToString(b[:8])
	return id, id + "." + base64.RawURLEncoding.EncodeToString(b[8:]), nil
}

// TokenDigest is what the server stores: the sha256 hex of the ASCII secret text after the dot.
func TokenDigest(token string) string {
	_, secret, _ := strings.Cut(token, ".")
	s := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(s[:])
}

// EncryptArgv is the command that credential new pipes the token into: the secret goes from stdin
// straight into the encrypted credential file, never through argv, env or disk in plain text.
func EncryptArgv() []string {
	return []string{"systemd-creds", "encrypt", "--name=" + CredentialName, "-", CredentialFile}
}
