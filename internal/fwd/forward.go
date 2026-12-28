package fwd

import (
	"io"
	"net"
	"time"
)

// dialTimeout bounds the dial of the target for one connection.
const dialTimeout = 5 * time.Second

// forward carries one accepted connection to target and back. Each direction ends with a
// half-close, so a peer that finished sending still receives the answer.
func forward(in net.Conn, target string, conns *connSet) {
	defer in.Close()
	if !conns.add(in) {
		return
	}
	defer conns.remove(in)
	out, err := net.DialTimeout("tcp", target, dialTimeout)
	if err != nil {
		return
	}
	defer out.Close()
	if !conns.add(out) {
		return
	}
	defer conns.remove(out)
	done := make(chan struct{})
	go func() {
		copyHalf(out, in)
		close(done)
	}()
	copyHalf(in, out)
	<-done
}

// copyHalf copies src to dst until src ends, then closes only the write side of dst.
func copyHalf(dst, src net.Conn) {
	io.Copy(dst, src)
	if tcp, ok := dst.(*net.TCPConn); ok {
		tcp.CloseWrite()
		return
	}
	dst.Close()
}
