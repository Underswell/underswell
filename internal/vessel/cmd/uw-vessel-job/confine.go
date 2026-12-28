package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
)

// confineProfile is the confinement profile, embedded so that the helper's own hash covers it. The helper
// never reads a profile from disk and has no switch to turn it off. The package's own checks hold the SHA-256
// of these bytes as a literal: a changed profile fails them, so the change is a reviewed one.
//
//go:embed confine.sb
var confineProfile string

// confineParams are the -D parameters the profile reads, in the order the run argument list gives them.
var confineParams = []string{"WS", "TC", "CLT", "OUT", "ERR"}

// confineProfileHash is the lowercase hex SHA-256 of the embedded profile bytes.
func confineProfileHash() string {
	sum := sha256.Sum256([]byte(confineProfile))
	return hex.EncodeToString(sum[:])
}
