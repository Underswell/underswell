package prep

import (
	"slices"
	"strings"
)

// goDeviceNames are the device names Windows reserves, as golang.org/x/mod lists them.
var goDeviceNames = strings.Fields("con prn aux nul com1 com2 com3 com4 com5 com6 com7 com8 com9 lpt1 lpt2 lpt3 lpt4 lpt5 lpt6 lpt7 lpt8 lpt9")

// goPathOK is the one grammar of a module or package path of a go.mod or a go.sum: what the Go toolchain accepts as an import
// path (module.CheckImportPath of golang.org/x/mod), which holds every module path. Elements are separated by one slash, are not
// empty, do not end in a dot, hold ASCII letters, digits and - . _ ~ + only, are no name Windows reserves for a device and do
// not end in a tilde and digits (both read before the first dot); the path does not start with a dash.
func goPathOK(p string) bool {
	return !strings.HasPrefix(p, "-") && !slices.ContainsFunc(strings.Split(p, "/"), func(e string) bool { return !goElemOK(e) })
}

func goElemOK(e string) bool {
	if e == "" || strings.HasSuffix(e, ".") {
		return false
	}
	for _, r := range e {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~+", r)) {
			return false
		}
	}
	short, _, _ := strings.Cut(e, ".")
	if slices.ContainsFunc(goDeviceNames, func(d string) bool { return strings.EqualFold(d, short) }) {
		return false
	}
	i := strings.LastIndexByte(short, '~')
	return i < 0 || i == len(short)-1 || strings.Trim(short[i+1:], "0123456789") != ""
}
