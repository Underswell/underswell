package openimage

import "strings"

// SplitAddress are the parts of a machine's address, USER@HOST or USER@HOST:PORT. port is "" for ssh's own port 22,
// so that one machine has one spelling. It only splits: CheckOn says whether an address can be used.
func SplitAddress(address string) (user, host, port string) {
	user, host, _ = strings.Cut(address, "@")
	host, port, _ = strings.Cut(host, ":")
	if port == "22" {
		port = ""
	}
	return user, host, port
}

// CanonicalAddress is the one spelling of address: without ":22". What is no such address stays as it is.
func CanonicalAddress(address string) string {
	if _, host, port := SplitAddress(address); port == "" && strings.HasSuffix(address, "@"+host+":22") {
		return strings.TrimSuffix(address, ":22")
	}
	return address
}
