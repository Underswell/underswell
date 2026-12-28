package prep

import (
	"slices"
	"strings"
)

// coreNames are the Node core module names that npm's validate-npm-package-name warns about for a new package.
var coreNames = []string{"assert", "async_hooks", "buffer", "child_process", "cluster", "console", "constants", "crypto", "dgram",
	"diagnostics_channel", "dns", "domain", "events", "fs", "http", "http2", "https", "inspector", "module", "net", "os", "path",
	"perf_hooks", "process", "punycode", "querystring", "readline", "repl", "stream", "string_decoder", "sys", "timers", "tls",
	"trace_events", "tty", "url", "util", "v8", "vm", "wasi", "worker_threads", "zlib"}

// urlSafe is true when every character is one that JavaScript's encodeURIComponent leaves as it is.
func urlSafe(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-_.!~*'()", c)) {
			return false
		}
	}
	return true
}

// oldName is npm's validate-npm-package-name for a package that already exists (no error): not empty, no start with a period, hyphen
// or underscore, not node_modules or favicon.ico in any case, and URL friendly (or @scope/name with both parts URL friendly and the
// name not starting with a period).
func oldName(name string) bool {
	if name == "" || strings.ContainsAny(name[:1], ".-_") || strings.EqualFold(name, "node_modules") || strings.EqualFold(name, "favicon.ico") {
		return false
	}
	user, pkg, scoped := strings.Cut(strings.TrimPrefix(name, "@"), "/")
	return urlSafe(name) || name[0] == '@' && scoped && user != "" && pkg != "" && !strings.Contains(pkg, "/") && pkg[0] != '.' && urlSafe(user) && urlSafe(pkg)
}

// newName is npm's validate-npm-package-name for a NEW package (no error and no warning, the rules of both npm 10 and npm 11): an
// old name that is also at most 214 bytes, lower case, no core module name and none of ~'!()* in the last segment.
func newName(name string) bool {
	last := name[strings.LastIndex(name, "/")+1:]
	return oldName(name) && len(name) <= 214 && strings.ToLower(name) == name && !slices.Contains(coreNames, name) && !strings.ContainsAny(last, "~'!()*")
}
