package proxy

import (
	"encoding/hex"
	"net/netip"
	"strconv"
)

// word4 reads a little-endian word of eight hexadecimal digits as an IPv4 address.
func word4(s string) (netip.Addr, bool) {
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 8 {
		return netip.Addr{}, false
	}
	return netip.AddrFrom4([4]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)}), true
}

// addr6 reads 32 hexadecimal digits as an IPv6 address.
func addr6(s string) (netip.Addr, bool) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 16 {
		return netip.Addr{}, false
	}
	return netip.AddrFrom16([16]byte(b)), true
}

// decimal tells whether s is a decimal number of a 32-bit counter, as the kernel prints the counters of an IPv4 route.
func decimal(s string) bool {
	_, err := strconv.ParseUint(s, 10, 32)
	return err == nil
}

// hexword tells whether s is exactly n hexadecimal digits, as the kernel prints the counters of an IPv6 route.
func hexword(s string, n int) bool {
	_, err := strconv.ParseUint(s, 16, 32)
	return len(s) == n && err == nil
}
