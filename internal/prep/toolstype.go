package prep

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"sync"

	"underswell/internal/sandbox"
)

// Tools is the engine's tools step: it finds a build tool already in the tools volume or fetches it with a fetcher
// container behind the tools proxy (download), checks it, unpacks it and puts it there, and gives the archive's sha256
// to record. One run at a time: the volume has one writer.
type Tools struct {
	Docker     sandbox.Docker
	ProxyImage string // the uw-proxy image
	CoreImage  string // the core image: its tar, cat and rm do the volume work
	Dir        string // a scratch directory of the engine's, for the archive and its unpacked tree

	mu    sync.Mutex
	newID func() string
}

var (
	toolName    = regexp.MustCompile("^(maven|gradle)$")
	toolVersion = regexp.MustCompile("^[0-9][0-9A-Za-z._-]*$")
	sumLine     = regexp.MustCompile("^[0-9a-f]{64}$")
)

func (t *Tools) id() string {
	if t.newID != nil {
		return t.newID()
	}
	var b [6]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
