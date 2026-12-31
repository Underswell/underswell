package mailer

// The key pair of Microsoft 365 (users design v3, section 7, choice 3a). It is made here; the private key is kept
// only as part of the mail's sealed secret, and only the certificate ever comes out.

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"time"
)

const (
	pemKey  = "PRIVATE KEY"
	pemCert = "CERTIFICATE"
)

var errPair = errors.New("not a key pair of the mail")

type pair struct {
	key *rsa.PrivateKey
	der []byte // the certificate
}

// NewPair makes a key and its certificate of two years: secret is both, to be sealed; certificate is the one file
// that is given out.
func NewPair(now time.Time) (secret, certificate []byte, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, errPair
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, errPair
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Underswell mail"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(2, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, errPair
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, errPair
	}
	certificate = pem.EncodeToMemory(&pem.Block{Type: pemCert, Bytes: der})
	secret = append(pem.EncodeToMemory(&pem.Block{Type: pemKey, Bytes: private}), certificate...)
	return secret, certificate, nil
}

// parsePair reads a secret of NewPair: exactly its two blocks.
func parsePair(secret []byte) (pair, error) {
	first, rest := pem.Decode(secret)
	if first == nil || first.Type != pemKey {
		return pair{}, errPair
	}
	second, rest := pem.Decode(rest)
	if second == nil || second.Type != pemCert || len(bytes.TrimSpace(rest)) != 0 {
		return pair{}, errPair
	}
	parsed, err := x509.ParsePKCS8PrivateKey(first.Bytes)
	if err != nil {
		return pair{}, errPair
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return pair{}, errPair
	}
	return pair{key: key, der: second.Bytes}, nil
}

// PairCertificate is the certificate of a pair, never its key, and the day it ends.
func PairCertificate(secret []byte) ([]byte, time.Time, error) {
	p, err := parsePair(secret)
	if err != nil {
		return nil, time.Time{}, err
	}
	c, err := x509.ParseCertificate(p.der)
	if err != nil {
		return nil, time.Time{}, errPair
	}
	return pem.EncodeToMemory(&pem.Block{Type: pemCert, Bytes: p.der}), c.NotAfter, nil
}
