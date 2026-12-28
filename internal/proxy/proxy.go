// Package proxy is the egress proxy of an attempt: an HTTP CONNECT-only forward proxy, deny by
// default, that resolves names itself and records every decision.
//
// Rules: CONNECT to an exact host:port of the allowlist only; names are resolved here,
// once per connection; IP literals are refused; private, loopback and link-local
// addresses are refused after resolution; no redirects exist in CONNECT; every
// connection produces exactly one logged decision.
//
// Promoted from spike/uwproxy with its tests. The allowlist and log parsers are new.
package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Decision is one record of the proxy's log. Every connection produces exactly one.
type Decision struct {
	Time     time.Time `json:"time"`
	Client   string    `json:"client"`
	Target   string    `json:"target"`
	Decision string    `json:"decision"` // "allow" | "deny"
	Reason   string    `json:"reason,omitempty"`
}

// Logger receives the decisions.
type Logger interface{ Record(Decision) }

// Resolver turns a name into addresses.
type Resolver interface {
	LookupNetIP(ctx context.Context, host string) ([]netip.Addr, error)
}

type netResolver struct{}

func netLookup(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// Config configures a Proxy.
type Config struct {
	Allow       []string // exact "host:port" entries
	Resolver    Resolver
	Log         Logger
	DialTimeout time.Duration
	// AddrOK decides whether a resolved address may be dialled. The default
	// refuses everything that is not a global unicast address.
	AddrOK func(netip.Addr) bool
	// DenyAddrs are further addresses never dialled (the installation host's); the default rule only.
	DenyAddrs []netip.Addr
	// Entries are allowlist entries with their exceptions (see Entry); each target is also allowed.
	Entries []Entry
}

// Proxy is the CONNECT-only forward proxy.
type Proxy struct {
	allow    map[string]bool
	resolver Resolver
	log      Logger
	timeout  time.Duration
	addrOK   func(netip.Addr) bool
	exceptions
}

func publicOnly(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsUnspecified() && !a.IsMulticast()
}

// normalize lower-cases the host and drops one trailing dot.
func normalize(hostport string) (host, port string, ok bool) {
	h, p, err := net.SplitHostPort(hostport)
	if err != nil || h == "" || p == "" {
		return "", "", false
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	return h, p, h != ""
}

// NewProxy builds a Proxy from its configuration.
func NewProxy(c Config) *Proxy {
	p := &Proxy{allow: map[string]bool{}, resolver: c.Resolver, log: c.Log, timeout: c.DialTimeout, addrOK: c.AddrOK}
	for _, e := range c.Allow {
		if h, port, ok := normalize(e); ok {
			p.allow[net.JoinHostPort(h, port)] = true
		}
	}
	for _, e := range c.Entries {
		if t, ok := p.exceptions.add(e); ok {
			p.allow[t] = true
		}
	}
	if p.resolver == nil {
		p.resolver = netResolver{}
	}
	if p.timeout == 0 {
		p.timeout = 10 * time.Second
	}
	if p.addrOK == nil {
		p.addrOK = publicOnly
		p.policy = func() (func(netip.Addr) bool, error) {
			own, err := localAddrs()
			if err != nil {
				return nil, err
			}
			return newDeny(c.DenyAddrs, own).has, nil
		}
	}
	return p
}

// Serve accepts connections on l until it is closed.
func (p *Proxy) Serve(l net.Listener) error {
	srv := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	err := srv.Serve(l)
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (p *Proxy) record(r *http.Request, target, decision, reason string) {
	p.log.Record(Decision{Time: time.Now().UTC(), Client: r.RemoteAddr, Target: target, Decision: decision, Reason: reason})
}

func (p *Proxy) deny(w http.ResponseWriter, r *http.Request, target string, status int, reason string) {
	p.record(r, target, "deny", reason)
	http.Error(w, "denied: "+reason, status)
}

// ServeHTTP handles one request; only CONNECT is served.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		p.deny(w, r, r.Host, http.StatusMethodNotAllowed, "method-not-connect")
		return
	}
	host, port, ok := normalize(r.Host)
	if !ok {
		p.deny(w, r, r.Host, http.StatusBadRequest, "bad-target")
		return
	}
	target := net.JoinHostPort(host, port)
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil && !p.literal[target] {
		p.deny(w, r, target, http.StatusForbidden, "ip-literal")
		return
	}
	if !p.allow[target] {
		p.deny(w, r, target, http.StatusForbidden, "not-allowlisted")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), p.timeout)
	defer cancel()
	dial, status, reason := p.pick(ctx, p.resolver, p.addrOK, host, target)
	if reason != "" {
		p.deny(w, r, target, status, reason)
		return
	}
	var err error
	var upstream net.Conn
	for _, a := range dial {
		upstream, err = p.exceptions.dial(ctx, p.timeout, net.JoinHostPort(a.String(), port))
		if err == nil {
			break
		}
	}
	if upstream == nil {
		p.deny(w, r, target, http.StatusBadGateway, "dial-failed")
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		upstream.Close()
		p.deny(w, r, target, http.StatusInternalServerError, "no-hijack")
		return
	}
	client, _, err := hj.Hijack()
	if err != nil {
		upstream.Close()
		p.record(r, target, "deny", "hijack-failed")
		return
	}
	p.record(r, target, "allow", "")
	_, _ = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n")
	var wg sync.WaitGroup
	wg.Add(2)
	pipe := func(dst, src net.Conn) {
		defer wg.Done()
		_, _ = io.Copy(dst, src)
		if tc, ok := dst.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}
	go pipe(upstream, client)
	go pipe(client, upstream)
	wg.Wait()
	client.Close()
	upstream.Close()
}

// JSONLog writes one JSON object per line.
type JSONLog struct {
	mu sync.Mutex
	W  io.Writer
}

// Record writes the decision as one line.
func (j *JSONLog) Record(d Decision) {
	j.mu.Lock()
	defer j.mu.Unlock()
	b, _ := json.Marshal(d)
	fmt.Fprintf(j.W, "%s\n", b)
}
