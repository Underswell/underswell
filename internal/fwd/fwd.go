// Package fwd is uw-fwd, the small TCP forwarder of the simple installation: it listens on one
// address and carries every connection to a target address in the same network namespace. The
// server keeps its loopback listen address and the host publishes the forwarder's port instead.
//
//	uw-fwd LISTEN TARGET
package fwd

import (
	"errors"
	"fmt"
	"net"
)

// Check refuses a pair of addresses the forwarder cannot serve: one that is not host:port, and a
// LISTEN that is the TARGET (the same text, or the same port with LISTEN on every address and
// TARGET on loopback), which would collide in the shared namespace or forward to itself.
func Check(listen, target string) error {
	lh, lp, err := net.SplitHostPort(listen)
	if err != nil {
		return fmt.Errorf("LISTEN %q is not host:port", listen)
	}
	th, tp, err := net.SplitHostPort(target)
	if err != nil {
		return fmt.Errorf("TARGET %q is not host:port", target)
	}
	if lp == tp && (lh == th || everyAddress(lh) && loopback(th)) {
		return errors.New("LISTEN and TARGET are the same address")
	}
	return nil
}

func everyAddress(host string) bool {
	ip := net.ParseIP(host)
	return host == "" || ip != nil && ip.IsUnspecified()
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}
