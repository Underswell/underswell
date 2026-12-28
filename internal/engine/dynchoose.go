package engine

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"underswell/internal/prep"
	"underswell/internal/toolchain"
)

// choose asks the policy for the toolchain of the declarations read.
func (pl *DynPlan) choose(pol *toolchain.Policy) error {
	var need toolchain.Need
	var notices []toolchain.Notice
	var err error
	switch pl.Ecosystem {
	case "jvm":
		need, err = toolchain.JDK(pl.Declared)
	case "dotnet":
		need, err = toolchain.SDK(pl.Declared)
	case "node":
		need, err = toolchain.NodeMajor(pl.Declared, pol.Versions("node"))
	case "rust":
		need, err = toolchain.RustVersion(pl.Declared, pol.Versions("rust"))
	case "go":
		need, err = toolchain.GoVersion(pl.Declared, pol.Versions("go"))
	case "python":
		need, notices, err = toolchain.PythonLocked(pl.Declared, pol.Versions("python"), prep.LockedWheels(pl.Build.File, pl.Data[pl.Build.File]))
	default:
		err = unsupported(pl.Ecosystem)
	}
	if err != nil {
		return err
	}
	ask := need
	if pl.Ecosystem == "dotnet" {
		if ask, err = dotnetNeed(pol, pl.Declared, need); err != nil {
			return err
		}
	}
	if pl.Base, err = pol.Base(pl.Ecosystem, ask); err != nil {
		return err
	}
	if pl.Ecosystem == "dotnet" {
		if err := runnerRefusal(pl.Declared, pl.Base.Version); err != nil {
			return err
		}
	}
	pl.Requested = need.Version
	if pl.Requested == "" {
		pl.Requested = pl.Base.Version
	}
	pl.Notices = append(toolchain.FrameworkNotices(pl.Declared), notices...)
	if pl.Ecosystem == "dotnet" {
		pl.runtimes(pol)
	}
	if pl.Ecosystem == "node" {
		pl.Tool, err = nodeTool(pl.Build, pl.Declared)
		return err
	}
	if pl.Ecosystem != "jvm" {
		return nil
	}
	tool := pl.Build.Tool
	if pl.Tool, pl.ToolSum, err = toolchain.Tool(tool, pl.Declared, pol.Tools[tool]); err != nil {
		return err
	}
	if tool == "gradle" {
		if err := pl.gradleJDK(pol, need); err != nil {
			return err
		}
	}
	d, err := toolchain.Distribution(tool, pl.Tool.Version, toolchain.Archive(tool, pl.Declared))
	pl.Dist = &d
	return err
}

// gradleJDK refuses a Gradle no offered JDK runs and, when the project declares no JDK, takes the one its Gradle runs
// on. A root build or settings script in Groovy is compiled by Gradle itself, which only newer releases do on a new JDK:
// 17 is taken for one only where the policy has an image of it that is not denied.
func (pl *DynPlan) gradleJDK(pol *toolchain.Policy, need toolchain.Need) error {
	// A file is present with nil bytes when it is empty. A script with nothing but blanks compiles nothing.
	has := func(name string) bool { _, ok := pl.Data[path.Join(pl.Root, name)]; return ok }
	content := func(name string) bool { return strings.TrimSpace(string(pl.Data[path.Join(pl.Root, name)])) != "" }
	groovy := content("settings.gradle") || !has("settings.gradle.kts") && !has("build.gradle.kts") && content("build.gradle")
	with17, err := pol.Base(pl.Ecosystem, toolchain.Need{Ecosystem: "jvm", What: "jdk", Version: "17", Exact: true, From: pl.Tool.From})
	usable := err == nil && !pol.Denied(with17.Pin)
	jdk := pl.Base.Version
	switch {
	case need.Version == "" && usable:
		jdk = "17"
	case need.Version != "" && need.Version != "17" && need.Version != "21":
		jdk = need.Version
	}
	if err := toolchain.GradleRuns(pl.Tool, groovy, jdk, need); err != nil {
		return err
	}
	if need.Version != "" || !usable || toolchain.GradleJDK(pl.Tool, groovy, pl.Base.Version) == "" {
		return nil
	}
	pl.Base, pl.Requested = with17, with17.Version
	return nil
}

// runtimes adds the policy's runtime image of each older netN.0 target; an older target the policy has no runtime
// for becomes a notice, not a refusal: a library of it still builds.
func (pl *DynPlan) runtimes(pol *toolchain.Policy) {
	sdk, _ := strconv.Atoi(pl.Base.Version)
	for _, d := range pl.Declared {
		n, _, ok := toolchain.Framework(d.Value)
		v := strconv.Itoa(n)
		if d.What != "target-framework" || !ok || n >= sdk || slices.ContainsFunc(pl.Runtimes, func(i toolchain.Image) bool { return i.Version == v }) {
			continue
		}
		if img, err := pol.Runtime(v, d); err == nil {
			pl.Runtimes = append(pl.Runtimes, img)
		} else {
			// One notice for such a target: the platform one says its .NET is served.
			pl.Notices = slices.DeleteFunc(pl.Notices, func(o toolchain.Notice) bool {
				return o.File == d.File && o.Line == d.Line && o.What == "the platform target "+d.Value
			})
			pl.Notices = append(pl.Notices, toolchain.Notice{What: "the target " + d.Value, File: d.File, Line: d.Line,
				Note: "the toolchain policy has no .NET " + v + " runtime image: that target cannot be run"})
		}
	}
}

// nodeTool is the package manager the root's package.json pins: the lock's own, exact for pnpm and Yarn.
func nodeTool(b toolchain.Build, ds []toolchain.Declared) (toolchain.Need, error) {
	var need toolchain.Need
	pkg := path.Join(path.Dir(b.File), "package.json")
	for _, d := range ds {
		if d.What != "package-manager" || d.File != pkg {
			continue
		}
		if n, _, _ := strings.Cut(strings.TrimSpace(d.Value), "@"); !nodeLaterManagersOpen && (strings.EqualFold(n, "pnpm") || strings.EqualFold(n, "yarn")) {
			name := "pnpm"
			if strings.EqualFold(n, "yarn") {
				name = "Yarn"
			}
			return need, toolchain.NodeLaterManager(name, d.File, d.Line)
		}
		pm, err := toolchain.ParsePackageManager(d)
		if err != nil {
			return need, err
		}
		if pm.Name != strings.TrimSuffix(b.Tool, "-berry") || pm.Name == "yarn" && (b.Tool == "yarn-berry") == strings.HasPrefix(pm.Version, "1.") {
			return need, &toolchain.Refusal{What: "the package manager " + d.Value, File: d.File, Line: d.Line, Why: "the lock file " + b.File + " names " + b.Tool}
		}
		if need.Version == "" && b.Tool != "npm" {
			need = toolchain.Need{Ecosystem: "node", What: b.Tool, Version: pm.Version, Exact: true, From: d}
		}
	}
	if need.Version == "" && b.Tool != "npm" {
		return need, &toolchain.Refusal{What: "the " + b.Tool + " version", File: pkg, Line: 1, Why: "set packageManager to an exact version such as pnpm@9.15.0"}
	}
	return need, nil
}

// exactNode is an engines.node value that names one version, so a patch above the image's is as plain as a pin's.
var exactNode = regexp.MustCompile("^=?v?[0-9]+[.][0-9]+[.][0-9]+$")

// nodeBuild is the build metadata semver allows after a +: non-empty dot-separated identifiers of letters, digits and hyphens.
var nodeBuild = regexp.MustCompile("^[0-9A-Za-z-]+([.][0-9A-Za-z-]+)*$")

// nodeExact is the one version a declaration names, or "": semver ignores blanks around it and a valid +build; a union or any
// other text after the + is no build, so it is no single version; a prerelease is refused when read.
func nodeExact(v string) string {
	v, build, plus := strings.Cut(strings.TrimSpace(v), "+")
	if plus && !nodeBuild.MatchString(build) {
		return ""
	}
	if exactNode.MatchString(v) {
		return v
	}
	return ""
}

// PatchRefusal refuses a declared patch above have, the version the composed image's probe obtained: the policy takes
// X.Y and the pinned image has one patch; an exact engines.node counts, a range does not.
func PatchRefusal(ds []toolchain.Declared, have string) error {
	for _, d := range ds {
		v, pin := d.Value, slices.Contains([]string{"go", "toolchain", "channel", "rust-version", "node"}, d.What)
		if d.What == "node-range" {
			v, pin = nodeExact(v), true
		}
		if pin && above(v, have) {
			return &toolchain.Refusal{What: "the " + d.Ecosystem + " " + d.Value, File: d.File, Line: d.Line, Why: "it is above the " + have + " of the pinned image: only that patch is available"}
		}
	}
	return nil
}

// above reports whether version a is higher than b by their numeric parts, up to the shorter.
func above(a, b string) bool {
	x, y := strings.Split(strings.TrimPrefix(strings.TrimPrefix(a, "="), "v"), "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}
