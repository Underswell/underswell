package proxy

import (
	"errors"
	"net"
	"net/netip"
)

// listInterfaces lists the interfaces of the host, a variable so that a caller can give the proxy another host.
var listInterfaces = netInterfaces

// netInterfaces reads the interfaces of the host with their state and their addresses; what it cannot read is an error.
func netInterfaces() ([]ifaceInfo, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, errors.New("proxy: the interfaces cannot be listed: " + err.Error())
	}
	var infos []ifaceInfo
	for _, ifc := range ifs {
		as, err := ifc.Addrs()
		if err != nil {
			return nil, errors.New("proxy: the addresses of " + ifc.Name + " cannot be read: " + err.Error())
		}
		in, err := infoOf(ifc.Name, ifc.Flags, as)
		if err != nil {
			return nil, err
		}
		infos = append(infos, in)
	}
	return infos, nil
}

// infoOf makes the interface of its name, its flags and its addresses. It is up when it is administratively up, whether or
// not its carrier runs: an address of it is held to the same rules as any other.
func infoOf(name string, fl net.Flags, as []net.Addr) (ifaceInfo, error) {
	in := ifaceInfo{Name: name, Up: fl&net.FlagUp != 0}
	for _, a := range as {
		n, ok := a.(*net.IPNet)
		if !ok {
			return in, errors.New("proxy: an address of " + name + " of an unknown kind: " + a.String())
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if !ok {
			return in, errors.New("proxy: an address of " + name + " that is not an IP address: " + a.String())
		}
		ones, _ := n.Mask.Size()
		in.Prefixes = append(in.Prefixes, netip.PrefixFrom(ip.Unmap(), ones))
	}
	return in, nil
}
