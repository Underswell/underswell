package proxy

import (
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"slices"
)

// localAddrs finds what the proxy must never dial on its own host: every network it is attached to, whole, and the next hop
// of every route. A variable, so that the list can be fixed from outside. It answers an error whenever it cannot show that the
// picture is complete (see buildLocal), a table cannot be read or is not exactly the format of Linux, a table is missing while
// an address of its family exists, or the routes changed while the interfaces were read. The proxy then refuses to serve; it
// never allows. Only the main IPv4 table is read.
var localAddrs = discoverLocal

// readFile reads a table, a variable so that a caller can give the proxy another host.
var readFile = os.ReadFile

// readTables reads the IPv4 table and the IPv6 table (nil: it does not exist).
func readTables() (string, *string, error) {
	b4, err := readFile("/proc/net/route")
	if err != nil {
		return "", nil, errors.New("proxy: the IPv4 route table cannot be read: " + err.Error())
	}
	b6, err := readFile("/proc/net/ipv6_route")
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return string(b4), nil, nil
	case err != nil:
		return "", nil, errors.New("proxy: the IPv6 route table cannot be read: " + err.Error())
	}
	t := string(b6)
	return string(b4), &t, nil
}

// discoverLocal reads the tables, lists the interfaces, reads the tables again, builds the answer from the second reading and
// gives it only when the two readings of the routes are the same.
func discoverLocal() ([]netip.Prefix, error) {
	a4, a6, err := readTables()
	if err != nil {
		return nil, err
	}
	infos, err := listInterfaces()
	if err != nil {
		return nil, err
	}
	b4, b6, err := readTables()
	if err != nil {
		return nil, err
	}
	out, err := buildLocal(infos, b4, b6)
	if err != nil {
		return nil, err
	}
	if !sameTables(a4, a6, b4, b6) {
		return nil, errors.New("proxy: the routes changed while the interfaces were read")
	}
	return out, nil
}

// sameTables tells whether two readings show the same routes (their counters apart); a text that is not understood differs.
func sameTables(a4 string, a6 *string, b4 string, b6 *string) bool {
	x, err1 := routes4(a4)
	y, err2 := routes4(b4)
	if err1 != nil || err2 != nil || !slices.Equal(x, y) || (a6 == nil) != (b6 == nil) {
		return false
	}
	if a6 == nil {
		return true
	}
	x, err1 = routes6(*a6)
	y, err2 = routes6(*b6)
	return err1 == nil && err2 == nil && slices.Equal(x, y)
}
