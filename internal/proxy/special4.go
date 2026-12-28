package proxy

// The IPv4 entries of the pinned table: the IANA IPv4 special-purpose registry and the multicast and reserved ranges.
func init() {
	specialUse = append(specialUse, []special{
		{"0.0.0.0/8", "this network"},
		{"0.0.0.0/32", "this host on this network"},
		{"100.64.0.0/10", "shared address space"},
		{"127.0.0.0/8", "loopback"},
		{"169.254.0.0/16", "link local, with the metadata address"},
		{"192.0.0.0/24", "IETF protocol assignments"},
		{"192.0.0.0/29", "dual-stack lite"},
		{"192.0.0.8/32", "IPv4 dummy address"},
		{"192.0.0.9/32", "port control anycast"},
		{"192.0.0.10/32", "traversal anycast"},
		{"192.0.0.170/32", "NAT64 discovery"},
		{"192.0.0.171/32", "DNS64 discovery"},
		{"192.0.2.0/24", "documentation 1"},
		{"192.31.196.0/24", "AS112 v4"},
		{"192.52.193.0/24", "AMT"},
		{"192.88.99.0/24", "deprecated 6to4 relay anycast"},
		{"192.88.99.2/32", "6a44 relay anycast"},
		{"192.175.48.0/24", "direct delegation AS112"},
		{"198.18.0.0/15", "benchmarking"},
		{"198.51.100.0/24", "documentation 2"},
		{"203.0.113.0/24", "documentation 3"},
		{"224.0.0.0/4", "multicast"},
		{"240.0.0.0/4", "reserved"},
		{"255.255.255.255/32", "limited broadcast"},
	}...)
}
