package proxy

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"
)

// routes6 reads a /proc/net/ipv6_route text: records of exactly ten fields, the destination 32 hexadecimal digits and its
// length two digits, the source 32 digits and its length two digits (at most 128), the next hop 32 digits, the metric, the
// counters and the flags eight digits each, and the interface the last field; anything else is an error. A source prefix
// that is not empty is kept in the route.
func routes6(text string) (routeTable, error) {
	var t routeTable
	for _, l := range strings.Split(text, nl) {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if len(f) != 10 {
			return nil, errors.New("proxy: a line of the IPv6 route table has " + strconv.Itoa(len(f)) + " fields, not 10: " + l)
		}
		dst, ok1 := addr6(f[0])
		src, ok2 := addr6(f[2])
		gw, ok3 := addr6(f[4])
		n, err1 := strconv.ParseUint(f[1], 16, 8)
		sn, err2 := strconv.ParseUint(f[3], 16, 8)
		fl, err3 := strconv.ParseUint(f[8], 16, 32)
		if !ok1 || !ok2 || !ok3 || err1 != nil || err2 != nil || err3 != nil || len(f[1]) != 2 || len(f[3]) != 2 || len(f[8]) != 8 ||
			n > 128 || sn > 128 || !hexword(f[5], 8) || !hexword(f[6], 8) || !hexword(f[7], 8) {
			return nil, errors.New("proxy: a record of the IPv6 route table is not understood: " + l)
		}
		if fl&(rtfReject|rtfCache) != 0 {
			continue
		}
		r := route{Iface: f[9], Dst: netip.PrefixFrom(dst, int(n)).Masked()}
		if !gw.IsUnspecified() {
			r.Gateway = gw
		}
		if sn != 0 {
			r.Src = netip.PrefixFrom(src, int(sn)).Masked()
		}
		t = append(t, r)
	}
	return t, nil
}
