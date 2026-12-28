package proxy

import "net"

// privatePort is the one port of the private-address exception: the exception is checked here, where the addresses
// are picked, for every path that reaches the proxy, whatever the entry says.
const privatePort = "443"

// onlyPort reports whether the target is on the port of the private-address exception.
func onlyPort(target string) bool {
	_, port, err := net.SplitHostPort(target)
	return err == nil && port == privatePort
}
