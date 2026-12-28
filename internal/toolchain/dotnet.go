package toolchain

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
)

// isMSBuild takes the project files and Directory.Build.props, whose elements are read as text, never evaluated.
func isMSBuild(name string) bool {
	for _, s := range []string{".csproj", ".fsproj", ".vbproj"} {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	return name == "Directory.Build.props"
}

// OfDotnet reports whether only a .NET plan reads the file: global.json and the MSBuild files.
func OfDotnet(file string) bool {
	name := path.Base(file)
	return name == "global.json" || isMSBuild(name)
}

// readGlobalJSON reads sdk.version, sdk.rollForward and the runner of the root global.json. A nested one is not read: every dotnet
// command runs from the project root, so it is only named (FrameworkNotices).
func readGlobalJSON(file string, data []byte) ([]Declared, error) {
	if path.Dir(file) != "." {
		return []Declared{{"dotnet", "nested-global-json", file, file, 1}}, nil
	}
	refuse := func(line int, why string) ([]Declared, error) {
		return nil, &Refusal{"the SDK of global.json", file, line, why}
	}
	var whole json.RawMessage
	if err := json.Unmarshal(data, &whole); err != nil {
		return refuse(1, "global.json is read as plain JSON, without comments: "+err.Error())
	}
	root, err := members(data, data, 0)
	if err != nil {
		return refuse(1, err.Error())
	}
	sdk := map[string]member{}
	if m, ok := root["sdk"]; ok {
		if sdk, err = members(data, m.raw, m.at); err != nil {
			return refuse(m.line, "sdk: "+err.Error())
		}
	}
	var out []Declared
	for _, f := range [][2]string{{"sdk", "version"}, {"roll-forward", "rollForward"}} {
		m, ok := sdk[f[1]]
		if !ok {
			continue
		}
		var v string
		if err := json.Unmarshal(m.raw, &v); err != nil {
			return refuse(m.line, "sdk."+f[1]+" is not a string")
		}
		if v != "" {
			out = append(out, Declared{"dotnet", f[0], v, file, m.line})
		}
	}
	if m, ok := sdk["paths"]; ok && string(m.raw) != "null" {
		// As dotnet does, an entry that is not a string is ignored.
		// The entries stay raw: decoding one of another kind, such as the number 1e400, can fail.
		var paths []json.RawMessage
		if json.Unmarshal(m.raw, &paths) != nil || !slices.ContainsFunc(paths, isHost) {
			return nil, &Refusal{"sdk.paths of global.json", file, m.line,
				"Underswell builds with the SDK installed in its image only: remove sdk.paths, or add $host$ to it"}
		}
	}
	if m, ok := root["test"]; ok {
		// A section or runner of another form names no runner here: dotnet judges it.
		if section, err := members(data, m.raw, m.at); err == nil {
			var v string
			if r, ok := section["runner"]; ok && json.Unmarshal(r.raw, &v) == nil && v != "" {
				out = append(out, Declared{"dotnet", "runner", v, file, r.line})
			}
		}
	}
	return out, nil
}

// isHost reports whether an entry of sdk.paths is the string $host$, the installed SDK.
func isHost(entry json.RawMessage) bool {
	var s string
	return json.Unmarshal(entry, &s) == nil && s == "$host$"
}

// RootSDK is what the root global.json asks of the SDK, its version and its rollForward together. Every choice and
// check of the SDK takes them from here.
func RootSDK(ds []Declared) (sdk Declared, roll string) {
	for _, d := range ds {
		if d.Ecosystem != "dotnet" || d.File != "global.json" {
			continue
		}
		switch d.What {
		case "sdk":
			sdk = d
		case "roll-forward":
			roll = d.Value
		}
	}
	return sdk, roll
}
