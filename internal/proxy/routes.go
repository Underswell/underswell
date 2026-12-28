package proxy

import (
	"errors"
	"math/bits"
	"net/netip"
	"strconv"
	"strings"
)

// route is one record of a route table: the interface, the network it reaches, its next hop (the zero address: none, the
// network is attached to the interface) and, for an IPv6 route chosen by its source, the source prefix (otherwise none).
type route struct {
	Iface   string
	Dst     netip.Prefix
	Gateway netip.Addr
	Src     netip.Prefix
}

// routeTable is the routes of a table, in its order. A reject route reaches nowhere and a cache entry is an exception of
// another route: neither is a route here.
type routeTable []route

const (
	rtfReject = 0x0200
	rtfCache  = 0x01000000
)

// header4 is the first line of /proc/net/route.
var header4 = "Iface Destination Gateway Flags RefCnt Use Metric Mask MTU Window IRTT"

// routes4 reads a /proc/net/route text: its header line exactly, then records of exactly eleven fields, with the interface,
// the destination, the gateway and the mask (little-endian words, the mask contiguous), the flags (four digits) and the six
// counters (decimal). Anything else is an error. A table of the header alone is a table with no route.
func routes4(text string) (routeTable, error) {
	lines := strings.Split(text, nl)
	if len(lines) == 0 || strings.Join(strings.Fields(lines[0]), " ") != header4 {
		return nil, errors.New("proxy: the IPv4 route table does not start with its header line")
	}
	var t routeTable
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if len(f) != 11 {
			return nil, errors.New("proxy: a line of the IPv4 route table has " + strconv.Itoa(len(f)) + " fields, not 11: " + l)
		}
		dst, ok1 := word4(f[1])
		gw, ok2 := word4(f[2])
		mask, ok3 := word4(f[7])
		fl, err := strconv.ParseUint(f[3], 16, 16)
		ok4 := true
		for _, i := range []int{4, 5, 6, 8, 9, 10} {
			ok4 = ok4 && decimal(f[i])
		}
		if !ok1 || !ok2 || !ok3 || !ok4 || err != nil || len(f[3]) != 4 {
			return nil, errors.New("proxy: a record of the IPv4 route table is not understood: " + l)
		}
		b := mask.As4()
		m := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
		n := bits.OnesCount32(m)
		if m != ^uint32(0)<<uint(32-n) {
			return nil, errors.New("proxy: a mask of the IPv4 route table is not contiguous: " + l)
		}
		if fl&rtfReject != 0 {
			continue
		}
		r := route{Iface: f[0], Dst: netip.PrefixFrom(dst, n).Masked()}
		if !gw.IsUnspecified() {
			r.Gateway = gw
		}
		t = append(t, r)
	}
	return t, nil
}
