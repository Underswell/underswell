package toolimage

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"underswell/internal/hostarch"
	"underswell/internal/toolchain"
)

var (
	// versionLine reads each toolchain's own version output down to its X.Y.Z (Go's first release prints X.Y).
	versionLine = map[string]*regexp.Regexp{
		"node": regexp.MustCompile("^v([0-9]+[.][0-9]+[.][0-9]+)$"),
		"rust": regexp.MustCompile("^rustc ([0-9]+[.][0-9]+[.][0-9]+) [(]"),
		"go":   regexp.MustCompile("^go version go([0-9]+[.][0-9]+(?:[.][0-9]+)?) linux/([a-z0-9]+)$"),
	}
	cargoLine     = regexp.MustCompile("^cargo ([0-9]+[.][0-9]+[.][0-9]+) [(]")
	semver        = regexp.MustCompile("^[0-9]+[.][0-9]+[.][0-9]+$")
	dotnetVersion = regexp.MustCompile(versionForm)
)

// coreBins is the number of executables uw-* the core image holds in /usr/local/bin.
const coreBins = "9"

// Check reads the probe's lines: git, GNU tar, sh, the core's binaries and the git steps must be there, and the
// toolchain must be the base's version (a JDK or SDK major, a Python minor; the obtained version is recorded) with
// every extra .NET runtime major, both Microsoft.NETCore.App and Microsoft.AspNetCore.App. A key printed twice is a
// refusal.
func Check(out, eco, version string, runtimes []string) (map[string]string, error) {
	return checkOn(hostarch.Here, out, eco, version, runtimes)
}

func checkOn(arch hostarch.Arch, out, eco, version string, runtimes []string) (map[string]string, error) {
	p, seen, twice := map[string]string{}, map[string]bool{}, false
	for _, l := range strings.Split(out, nl) {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		twice, seen[k] = twice || seen[k], true
		if v = strings.TrimSpace(v); v != "" {
			p[k] = v
		}
	}
	tool := map[string]string{"jvm": "java", "dotnet": "dotnet", "python": "python", "node": "node", "rust": "rustc", "go": "go"}[eco]
	v := p[tool]
	if re := versionLine[eco]; re != nil {
		v = ""
		if m := re.FindStringSubmatch(p[tool]); m != nil && (eco != "go" || m[2] == arch.Go) {
			v = m[1]
		}
	}
	ok := !twice && strings.HasPrefix(p["git"], "git version ") && p["env"] != "" && strings.Contains(p["tar"], "GNU tar") &&
		p["sh"] == "ok" && p["bins"] == coreBins && p["commit"] == "ok" && tool != "" && v != "" && (v == version || strings.HasPrefix(v, version+"."))
	ok = ok && (eco == "go" || p["modseed"] == "ok") // the start step module-seed passes on the composition's empty /opt/uw/modseed; Go's seed is mounted
	switch eco {
	case "dotnet":
		ok = ok && dotnetVersion.MatchString(v)
	case "node":
		ok = ok && semver.MatchString(p["npm"]) && semver.MatchString(p["corepack"])
	case "rust":
		m := cargoLine.FindStringSubmatch(p["cargo"])
		ok = ok && m != nil && m[1] == v && p["cc"] == "ok"
	}
	for _, m := range runtimes {
		ok = ok && holdsMajor(p["runtimes"], m) && holdsMajor(p["aspnet"], m)
	}
	if !ok {
		return nil, errors.New("toolimage: the probe of the composed " + eco + " " + version + " image failed: " + strings.ReplaceAll(strings.TrimSpace(out), nl, "; "))
	}
	p["obtained"] = v
	return p, nil
}

// holdsMajor reports whether the listed versions hold a complete one of the major.
func holdsMajor(list, major string) bool {
	return slices.ContainsFunc(strings.Fields(list), func(v string) bool {
		return strings.HasPrefix(v, major+".") && dotnetVersion.MatchString(v)
	})
}

var goForm = regexp.MustCompile("^([0-9]+)[.]([0-9]+)(?:[.]([0-9]+))?$")

// goParts is a Go version's major, minor and patch (0 when it names none).
func goParts(v string) []int {
	m := goForm.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	out := make([]int, 3)
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out
}

// CheckGo refuses an image whose Go is below a go or toolchain line of go.mod, down to the patch (the Go stays local).
func CheckGo(ds []toolchain.Declared, have string) error {
	h := goParts(have)
	for _, d := range ds {
		if w := goParts(d.Value); d.Ecosystem == "go" && (w == nil || h == nil || h[0] != w[0] || h[1] < w[1] || h[1] == w[1] && h[2] < w[2]) {
			return &toolchain.Refusal{What: "the Go " + d.Value, File: d.File, Line: d.Line, Why: "go.mod's " + d.What + " line is above the image's Go " + have}
		}
	}
	return nil
}
