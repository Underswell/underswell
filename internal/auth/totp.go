package auth

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"time"
)

// TOTP per RFC 6238 on the standard library: HMAC-SHA1, 6 digits, a 30 s step, and the current step
// ±1 accepted. Replay (a step at or before the last accepted one) is refused by the store, in one
// conditional statement.

const (
	totpDigits = 6
	totpPeriod = 30 // seconds
	// TOTPSecretSize is the length of a new TOTP secret: 160 bits (RFC 4226 §4).
	TOTPSecretSize = 20
)

// TOTPStep is the RFC 6238 time step of t: floor(unix seconds / 30).
func TOTPStep(t time.Time) int64 { return t.Unix() / totpPeriod }

// TOTPCode is the 6-digit code of a step (RFC 4226 HOTP with the step as the counter).
func TOTPCode(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, value%1_000_000)
}

// MatchTOTP returns the step whose code equals code, among the step of now and one on either
// side. Every candidate is compared, in constant time, whatever matches first.
func MatchTOTP(secret []byte, code string, now time.Time) (int64, bool) {
	if len(code) != totpDigits {
		return 0, false
	}
	current := TOTPStep(now)
	var matched int64
	found := 0
	for _, step := range []int64{current - 1, current, current + 1} {
		if subtle.ConstantTimeCompare([]byte(TOTPCode(secret, step)), []byte(code)) == 1 {
			matched, found = step, 1
		}
	}
	return matched, found == 1
}
