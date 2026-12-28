package toolchain

import (
	"fmt"
	"regexp"
	"strconv"
)

// Notice is a named notice in the form: what the project declares, the file and line, and what Underswell does
// about it. It refuses nothing.
type Notice struct {
	What string
	File string
	Line int
	Note string
}

func (n Notice) String() string {
	return fmt.Sprintf("%s (%s:%d): %s", n.What, n.File, n.Line, n.Note)
}

// netFramework is a .NET Framework target framework moniker: net20 to net481.
var netFramework = regexp.MustCompile("(?i)^net[1-4][0-9]{0,2}$")

// FrameworkNotices names what a .NET project declares that Underswell does not serve: each .NET Framework target, which
// cannot run on Linux, so its route is Vessel Windows (a later stage) and a library still builds through the
// reference-assembly packages; the platform part of a target such as net9.0-windows; each nested global.json, which is
// ignored; and each project file that is not readable XML.
func FrameworkNotices(ds []Declared) []Notice {
	var out []Notice
	for _, d := range ds {
		if d.Ecosystem != "dotnet" {
			continue
		}
		switch n, platform, ok := Framework(d.Value); {
		case d.What == "nested-global-json":
			out = append(out, Notice{"the nested " + d.File, d.File, d.Line,
				"it is ignored: every dotnet command runs from the project root, so only the root global.json counts"})
		case d.What == "unreadable-project":
			out = append(out, Notice{"the project file " + d.File, d.File, d.Line, "it is not readable XML, so no target framework is taken from it"})
		case d.What != "target-framework":
		case netFramework.MatchString(d.Value):
			out = append(out, Notice{"the .NET Framework target " + d.Value, d.File, d.Line,
				"it cannot run on Linux: nothing that targets it runs in the Linux sandbox (route: Vessel Windows, a later stage); a library still builds for it through the reference-assembly packages"})
		case ok && n >= 5 && platform != "":
			out = append(out, Notice{"the platform target " + d.Value, d.File, d.Line,
				"its platform part cannot run on Linux: only .NET " + strconv.Itoa(n) + " itself is served"})
		}
	}
	return out
}
