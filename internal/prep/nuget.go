package prep

import (
	"errors"
	"path"
	"strings"
)

// nugetConfig is the NuGet.Config of a preparation: nuget.org only; slice 2 adds the company sources.
const nugetConfig = "<configuration><packageSources><clear /><add key='nuget.org' value='https://api.nuget.org/v3/index.json' />" +
	"</packageSources></configuration>" + nl

// NuGet is the NuGet recipe: dotnet restore of the one root (DetectBuild) into the global packages folder
// /out/nuget-pk, locked when the project locks, HOME=/tmp (spike change 9: the NuGet migration mutex fails under /)
// and revocation offline (no CRL or OCSP host). The global packages folder becomes the observer's fallback folder;
// Feed lays its packages flat into /out/nuget-feed.
func NuGet(root string, locked bool) Recipe {
	argv := []string{"/opt/uw/dotnet/dotnet", "restore", path.Join(work, root), "--configfile", "/tmp/uw/NuGet.Config",
		"--packages", "/out/nuget-pk", "-p:NuGetAudit=false", "-nodeReuse:false"}
	if locked {
		argv = append(argv, "--locked-mode")
	}
	return Recipe{Version: "nuget-2", Argv: argv, Hosts: []string{"api.nuget.org:443"}, Keep: []string{"nuget-pk", "nuget-feed"}, Dirs: []string{"nuget-pk", "nuget-feed"},
		Env: []string{"HOME=/tmp", "DOTNET_CLI_HOME=/tmp", "DOTNET_NOLOGO=1", "DOTNET_CLI_TELEMETRY_OPTOUT=1",
			"NUGET_CERT_REVOCATION_MODE=offline", "MSBUILDDISABLENODEREUSE=1", viaProxy},
		Files: []BundleFile{{"/tmp/uw/NuGet.Config", nugetConfig}}}
}

// Feed maps each package of the global packages folder (paths under /out) to its place in the flat feed; two
// packages with one file name are refused.
func Feed(paths []string) (map[string]string, error) {
	feed, seen := map[string]string{}, map[string]bool{}
	for _, p := range paths {
		if !strings.HasPrefix(p, "nuget-pk/") || !strings.HasSuffix(p, ".nupkg") {
			continue
		}
		name := path.Base(p)
		if seen[name] {
			return nil, errors.New("prep: two packages named " + name)
		}
		seen[name], feed[p] = true, "nuget-feed/"+name
	}
	return feed, nil
}
