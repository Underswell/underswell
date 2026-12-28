package toolimage

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	labelForm  = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
	letterForm = regexp.MustCompile("^[a-z]")
)

// registryHost says whether name (lower case, no port) and port (empty or digits) are a registry that Docker takes as one in
// a reference: its first part is a registry only with a dot or a port (a single word is a Docker Hub namespace, so
// "mirror/library/python" would go to Docker Hub). Labels are letters, digits and hyphens; the last label starts with a
// letter, which refuses every IP literal (dotted, decimal or hexadecimal); Docker Hub's own names are refused.
func registryHost(name, port string) bool {
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return false
		}
	}
	if (!strings.Contains(name, ".") && port == "") || len(name) > 253 || name == "docker.io" || strings.HasSuffix(name, ".docker.io") {
		return false
	}
	ls := strings.Split(name, ".")
	for _, l := range ls {
		if !labelForm.MatchString(l) {
			return false
		}
	}
	return letterForm.MatchString(ls[len(ls)-1])
}
