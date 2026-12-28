// Command uw-proxy is the egress proxy of an attempt: CONNECT only, to the exact
// host:port entries of its allowlist file, one JSON line per decision on stdout.
//
//	uw-proxy --allowlist <file> [--listen :3128] [--probe] [--exceptions] [--deny-addrs a,b]
package main

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"time"

	"underswell/internal/proxy"
)

func main() {
	listen, file, deny, probe, exceptions, denySet := ":3128", "", "", false, false, false
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--listen", "--allowlist", "--deny-addrs":
			flag := os.Args[i]
			i++
			if i >= len(os.Args) {
				fmt.Fprintln(os.Stderr, "uw-proxy:", flag, "takes an argument")
				os.Exit(2)
			}
			switch {
			case flag == "--listen":
				listen = os.Args[i]
			case flag == "--allowlist":
				file = os.Args[i]
			case denySet:
				fmt.Fprintln(os.Stderr, "uw-proxy: --deny-addrs is given once")
				os.Exit(2)
			default:
				deny, denySet = os.Args[i], true
			}
		case "--probe":
			probe = true
		case "--exceptions":
			exceptions = true
		default:
			usage()
		}
	}
	if file == "" {
		usage()
	}
	if err := proxy.CheckMode(probe, exceptions, denySet); err != nil {
		fmt.Fprintln(os.Stderr, "uw-proxy:", err)
		os.Exit(2)
	}
	var denied []netip.Addr
	if denySet {
		var err error
		if denied, err = proxy.ParseAddrs(deny); err != nil {
			fmt.Fprintln(os.Stderr, "uw-proxy:", err)
			os.Exit(2)
		}
	}
	f, err := os.Open(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "uw-proxy: %v\n", err)
		os.Exit(1)
	}
	entries, err := proxy.LoadAllowlist(f, exceptions)
	_ = f.Close()
	if err != nil {
		fmt.Fprintf(os.Stderr, "uw-proxy: %v\n", err)
		os.Exit(1)
	}
	allow := proxy.Targets(entries)
	if probe {
		d := net.Dialer{Timeout: 5 * time.Second}
		report, ok := proxy.Probe(allow, d.Dial)
		fmt.Fprintf(os.Stderr, "uw-proxy probe: %s\n", report)
		if ok {
			os.Exit(0)
		}
		os.Exit(1)
	}
	l, err := net.Listen("tcp", listen)
	if err != nil {
		fmt.Fprintf(os.Stderr, "uw-proxy: listen: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "uw-proxy listening on %s, allowlist %v\n", l.Addr(), allow)
	p := proxy.NewProxy(proxy.Config{Entries: entries, DenyAddrs: denied, Log: &proxy.JSONLog{W: os.Stdout}})
	if err := p.Ready(); err != nil {
		fmt.Fprintln(os.Stderr, "uw-proxy:", err)
		os.Exit(1)
	}
	if err := p.Serve(l); err != nil {
		fmt.Fprintf(os.Stderr, "uw-proxy: serve: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: uw-proxy --allowlist <file> [--listen addr] [--probe] [--exceptions] [--deny-addrs a,b]")
	os.Exit(2)
}
