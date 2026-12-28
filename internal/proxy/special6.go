package proxy

// The IPv6 entries of the pinned table: the IANA IPv6 special-purpose registry, the multicast range and the metadata address of AWS.
func init() {
	specialUse = append(specialUse, []special{
		{"::/128", "unspecified"},
		{"::1/128", "loopback"},
		{"::/96", "deprecated IPv4-compatible, with the two above"},
		{"64:ff9b::/96", "IPv4-IPv6 translation"},
		{"64:ff9b:1::/48", "local-use translation"},
		{"100::/64", "discard only"},
		{"100:0:0:1::/64", "dummy prefix"},
		{"2001::/23", "IETF protocol assignments"},
		{"2001::/32", "Teredo"},
		{"2001:1::1/128", "port control anycast"},
		{"2001:1::2/128", "traversal anycast"},
		{"2001:1::3/128", "DNS-SD service registration anycast"},
		{"2001:2::/48", "benchmarking"},
		{"2001:3::/32", "AMT"},
		{"2001:4:112::/48", "AS112 v6"},
		{"2001:10::/28", "ORCHID, deprecated"},
		{"2001:20::/28", "ORCHIDv2"},
		{"2001:30::/28", "drone remote ID"},
		{"2001:db8::/32", "documentation"},
		{"2002::/16", "6to4"},
		{"2620:4f:8000::/48", "direct delegation AS112"},
		{"3fff::/20", "documentation"},
		{"5f00::/16", "segment routing SIDs"},
		{"fe80::/10", "link local"},
		{"fec0::/10", "site local, deprecated"},
		{"ff00::/8", "multicast"},
		{"fd00:ec2::254/128", "metadata address of AWS"},
	}...)
}
