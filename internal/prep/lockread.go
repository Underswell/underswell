package prep

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strconv"

	"underswell/internal/toolchain"
)

// MaxLockBytes is the largest package-lock.json the lock run may hand over: a lock of exactly this size is read, one byte more is refused.
const MaxLockBytes = 8 << 20

// Lock is the lock file the lock run wrote: its bytes, their sha256 (hex) and the Git blob id (hex) the commit that carries them has.
type Lock struct {
	Data           []byte
	SHA256, BlobID string
}

// ReadLock reads the lock file the lock run wrote from r (the file of the cache's /out, read once). It refuses with a *LockRefusal
// an answer that cannot be read whole (a read error, even after some bytes), one that is empty or only white space, one larger than
// MaxLockBytes, and one that is no npm lock the install reads (toolchain.CheckNodeLock: not JSON, trailing data, a source that is
// no registry package, a missing integrity). Anything it returns passed all four.
func ReadLock(r io.Reader) (Lock, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxLockBytes+1))
	switch {
	case err != nil:
		return Lock{}, &LockRefusal{"read", "the lock file could not be read whole: " + err.Error()}
	case len(data) > MaxLockBytes:
		return Lock{}, &LockRefusal{"too-large", "the lock file is larger than " + strconv.Itoa(MaxLockBytes) + " bytes"}
	case len(bytes.TrimSpace(data)) == 0:
		return Lock{}, &LockRefusal{"empty", "the lock file is empty (only white space)"}
	}
	if err := toolchain.CheckNodeLock("npm", "package-lock.json", data); err != nil {
		return Lock{}, &LockRefusal{"invalid", err.Error()}
	}
	sum, blob := sha256.Sum256(data), sha1.New()
	blob.Write([]byte("blob " + strconv.Itoa(len(data))))
	blob.Write([]byte{0})
	blob.Write(data)
	return Lock{data, hex.EncodeToString(sum[:]), hex.EncodeToString(blob.Sum(nil))}, nil
}
