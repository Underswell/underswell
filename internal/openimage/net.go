package openimage

import (
	"context"
	"fmt"
	"hash/fnv"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// The servers a project's settings name (the field outside) are cut off from its containers: names lead to
// 127.0.0.1 and addresses to a blackhole route. This is no gate: an entry that names no server is passed
// over.

// once joins lists of entries: each entry once, in their order.
func once(lists ...[]string) (all []string) {
	seen := map[string]bool{}
	for _, list := range lists {
		for _, entry := range list {
			if !seen[entry] {
				seen[entry], all = true, append(all, entry)
			}
		}
	}
	return all
}

var hostName = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)*\.[a-z][a-z0-9-]*$`)

// Targets reads the names and the addresses (or ranges) out of entries such as "db.example.com:5432",
// "postgres://user:password@10.0.0.5/db" or "mail: smtp.example.com". This machine's own names are not taken.
func Targets(cut []string) (names, addresses []string) {
	for _, entry := range cut {
		for _, word := range strings.FieldsFunc(strings.ToLower(entry), func(r rune) bool { return strings.ContainsRune(" \t\n,;()\"'<>=", r) }) {
			if _, rest, ok := strings.Cut(word, "://"); ok {
				word, _, _ = strings.Cut(rest, "/")
				word = word[strings.LastIndex(word, "@")+1:]
				word, _, _ = strings.Cut(word, "?")
			}
			if host, _, err := net.SplitHostPort(word); err == nil {
				word = host
			}
			if _, ok := asRange(word); !ok { // an address or a range is read again as it is
				word = strings.Trim(word, ".:[]")
			}
			if p, ok := asRange(word); ok {
				switch a := p.Addr(); {
				case !p.IsSingleIP():
					if p.Bits() > 0 {
						addresses = append(addresses, p.String())
					}
				case !a.IsLoopback() && !a.IsUnspecified():
					addresses = append(addresses, a.String())
				}
			} else if hostName.MatchString(word) && !strings.HasSuffix(word, ".localhost") {
				names = append(names, word)
			}
		}
	}
	slices.Sort(names)
	slices.Sort(addresses)
	return slices.Compact(names), slices.Compact(addresses)
}

// asRange gives the one form in which an address or a range is compared and routed: IPv4 written as IPv6
// becomes IPv4, a range has no host bits, and an address is the range of itself alone.
func asRange(word string) (netip.Prefix, bool) {
	p, err := netip.ParsePrefix(word)
	if a, notAddr := netip.ParseAddr(word); notAddr == nil {
		p, err = netip.PrefixFrom(a, a.BitLen()), nil
	}
	if a := p.Addr(); err == nil && a.Is4In6() && p.Bits() >= 96 {
		p = netip.PrefixFrom(a.Unmap(), p.Bits()-96)
	}
	return p.Masked(), err == nil
}

// NetArgs are the docker arguments of a container without a network, or with the names of cut led to itself.
func NetArgs(cut []string, offline bool) []string {
	if offline {
		return []string{"--network=none"}
	}
	var args []string
	names, _ := Targets(cut)
	for _, name := range names {
		args = append(args, "--add-host="+name+":127.0.0.1")
	}
	return args
}

// Each project has a network of its own, for all its containers: on Docker's default one every project reaches
// every other's servers. It is made when it is missing and removed with the last container that is on it. It carries
// labelNet: a network of the same name without it is another's, which is neither used nor removed.
func (d Docker) NetworkName(project string) string { return d.name("net-" + project) }

func (d Docker) projectNetwork(ctx context.Context, project string) (string, error) {
	network := d.NetworkName(project)
	if err := d.makeNetwork(ctx, network); err != nil {
		if !strings.Contains(err.Error(), "already exists") {
			return "", fmt.Errorf("the project's network: %w", err)
		}
		if !ownNetwork(ctx, d.Output, network) {
			return "", fmt.Errorf("the project's network: %s is there and was not made by Underswell: remove it (docker network rm %s) or give the project another name", network, network)
		}
	}
	return "--network=" + network, nil
}

const labelNet = "uw.open.net"

// makeNetwork gives the network one of 2048 small ranges. By itself Docker has about 30 ranges, and each open project
// keeps one: they are left to the tasks' containers. Without a small range Docker chooses.
func (d Docker) makeNetwork(ctx context.Context, network string) error {
	h := fnv.New32a()
	h.Write([]byte(network))
	for i := range uint32(64) {
		n := (h.Sum32() + i) % 2048
		subnet := fmt.Sprintf("--subnet=198.18.%d.%d/27", n/8, n%8*32)
		_, err := d.run(ctx, nil, "network", "create", "--label="+labelNet+"=1", subnet, network)
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "overlap") {
			break
		}
	}
	_, err := d.run(ctx, nil, "network", "create", "--label="+labelNet+"=1", network)
	return err
}

func ownNetwork(ctx context.Context, do Command, network string) bool {
	label, err := do(ctx, "network", "inspect", "--format", `{{index .Labels "`+labelNet+`"}}`, network)
	return err == nil && strings.TrimSpace(label) == "1"
}

// DropNetwork removes a project's network when no container is on it, not even a stopped one. false: it is still
// there, with a container on it (also one that is just going away) or because the daemon did not remove it.
func DropNetwork(ctx context.Context, do Command, network string) bool {
	used, err := do(ctx, "ps", "--all", "--quiet", "--filter", "network="+network)
	if err != nil || strings.TrimSpace(used) != "" {
		return false
	}
	if !ownNetwork(ctx, do, network) {
		return true
	}
	_, err = do(ctx, "network", "rm", network)
	return err == nil
}

// The routes are set from a helper container that shares the network and alone has NET_ADMIN, so that nothing
// in the project's container can undo them. The gateway and the name servers stay, or nothing would be reached.
const routeScript = `keep=" $(ip route show default | awk '{print $3}') $(awk '/^nameserver/{print $2}' /etc/resolv.conf | tr '\n' ' ') $(sed -n 's/^# ExtServers: \[\(.*\)\]/\1/p' /etc/resolv.conf) "
for a in "$@"; do
case "$keep" in *" $a "*) continue;; esac
ip route replace blackhole "$a" || { case "$a" in *:*) [ -z "$(ip -6 route show default)" ];; *) false;; esac; } || exit 1
done`

func (d Docker) helper() string {
	if d.Helper != "" {
		return d.Helper
	}
	return d.name("base:helper")
}

var lookup = net.DefaultResolver.LookupHost // of this machine; a test replaces it

// Isolate gives the running container a blackhole route to every address of cut and to every address that its
// names have on this machine. It is called again after each start of the container.
func (d Docker) Isolate(ctx context.Context, container string, cut []string) error {
	names, addresses := Targets(cut)
	for _, name := range names {
		found, _ := lookup(ctx, name) // a name without an address is cut by its line in /etc/hosts
		_, more := Targets(found)
		addresses = append(addresses, more...)
	}
	if len(addresses) == 0 {
		return nil
	}
	slices.Sort(addresses)
	args := []string{"run", "--rm", "--network=container:" + container, "--cap-add=NET_ADMIN", "--user=0:0", "--entrypoint=sh", d.helper(), "-c", routeScript, "sh"}
	if _, err := d.run(ctx, nil, append(args, slices.Compact(addresses)...)...); err != nil {
		return fmt.Errorf("the servers of the field outside could not be cut off: %w", err)
	}
	return nil
}
