package toolchain

import (
	"regexp"
	"strconv"

	"underswell/internal/hostarch"
)

// wheelPlatforms is a platform tag of linux on the bookworm image (glibc 2.36, the group when given).
var wheelPlatforms = map[hostarch.Arch]*regexp.Regexp{
	hostarch.AMD64: regexp.MustCompile("^(?:any|linux_x86_64|manylinux(?:1|2010|2014)_x86_64|manylinux_2_([0-9]{1,3})_x86_64)$"),
	hostarch.ARM64: regexp.MustCompile("^(?:any|linux_aarch64|manylinux2014_aarch64|manylinux_2_([0-9]{1,3})_aarch64)$"),
}

// imageGlibc is the minor of the glibc 2 of the Python images.
const imageGlibc = 36

func imagePlatform(arch hostarch.Arch, tag string) bool {
	m := wheelPlatforms[arch].FindStringSubmatch(tag)
	if m == nil {
		return false
	}
	glibc, _ := strconv.Atoi(m[1])
	return glibc <= imageGlibc
}

// tagFits: pyX or pyXY up to y with abi none; cpXY with its own abi or none; cp3Y-abi3 up to y. A free-threaded abi
// (cpXYt) fits nothing. The tags are exact texts: no number is parsed from them.
func tagFits(py, abi string, x, y int) bool {
	major := strconv.Itoa(x)
	cp := "cp" + major + strconv.Itoa(y)
	switch abi {
	case "none":
		return py == cp || py == "py"+major || upTo(py, "py"+major, y)
	case cp:
		return py == cp
	case "abi3":
		return x == 3 && upTo(py, "cp3", y)
	}
	return false
}

// upTo reports whether tag is prefix followed by one of 0 to y.
func upTo(tag, prefix string, y int) bool {
	for n := 0; n <= y; n++ {
		if tag == prefix+strconv.Itoa(n) {
			return true
		}
	}
	return false
}
