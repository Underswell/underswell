package prep

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
)

// crlf ends a line of the CONNECT request.
const crlf = string(rune(13)) + nl

// tunnel opens a CONNECT tunnel to addr (host:port) through the proxy and gives the TLS connection over it, verified
// against pool and named by the host.
func tunnel(ctx context.Context, proxy, addr string, pool *x509.CertPool) (net.Conn, error) {
	conn, err := dialProbeProxy(ctx, proxy)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	fail := func(c classed) (net.Conn, error) { conn.Close(); return nil, c }
	if _, err := io.WriteString(conn, "CONNECT "+addr+" HTTP/1.1"+crlf+"Host: "+addr+crlf+crlf); err != nil {
		return fail("other")
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	if err != nil {
		return fail(map[bool]classed{true: "timeout", false: "other"}[timedOut(ctx, err)])
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fail(connectClass(string(b)))
	}
	host, _, _ := net.SplitHostPort(addr)
	tc := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: pool, MinVersion: tls.VersionTLS12})
	if err := tc.HandshakeContext(ctx); err != nil {
		return fail(map[bool]classed{true: "timeout", false: "tls"}[timedOut(ctx, err)])
	}
	return tc, nil
}
