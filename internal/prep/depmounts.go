package prep

import (
	"slices"

	"underswell/internal/evidence"
	"underswell/internal/sandbox"
)

// DepMounts are the read-only mounts a tool container of a prepared task takes: the build tool of the tools volume at
// toolDir (a JVM tool only) and the caches of the preparation's volume that the ecosystem's tools read: Node's
// node_modules, Rust's vendor directory and Go's module seed (whose pkg/mod stays below it) as well.
func DepMounts(eco, tool, toolDir, volume string) []sandbox.DepMount {
	var ms []sandbox.DepMount
	add := func(vol, sub, target string) {
		ms = append(ms, sandbox.DepMount{Volume: vol, Subpath: sub, Target: target})
	}
	switch {
	case eco == "jvm" && tool == "maven":
		add(ToolsVolume, toolDir, "/opt/uw/maven")
		add(volume, "m2", "/opt/uw/m2")
	case eco == "jvm" && tool == "gradle":
		add(ToolsVolume, toolDir, "/opt/uw/gradle")
		add(volume, "gh/caches", "/opt/uw/gradle-ro")
	case eco == "dotnet":
		add(volume, "nuget-feed", "/opt/uw/nuget-feed")
		add(volume, "nuget-pk", "/opt/uw/nuget-pk")
	case eco == "python":
		add(volume, "pylib", "/opt/uw/pylib")
	case eco == "node":
		add(volume, "node_modules", "/node_modules")
	case eco == "rust":
		add(volume, "vendor", "/opt/uw/vendor")
	case eco == "go":
		add(volume, "modseed", "/opt/uw/modseed")
	}
	return ms
}

// ToolDirOf is the subpath of the tools volume that holds a build tool (a JVM tool only; ToolSubpath of its distribution).
func ToolDirOf(tool, version string) string {
	if tool == "maven" || tool == "gradle" {
		return tool + "/" + version
	}
	return ""
}

// DepMountsOf are the mounts of a recorded preparation: the verifier's, the same as the sandbox's.
func DepMountsOf(dep evidence.DependencyPreparation) []sandbox.DepMount {
	return DepMounts(dep.Ecosystem, dep.BuildTool, ToolDirOf(dep.BuildTool, dep.BuildToolVersion), dep.Volume)
}

// DepMountsFor are the mounts the sandbox takes of a preparation made from in, on volume.
func DepMountsFor(in KeyInput, volume string) []sandbox.DepMount {
	return DepMounts(in.Ecosystem, in.Tool, ToolDirOf(in.Tool, in.ToolVersion), volume)
}

// MountsAgree refuses a record whose mount selection (DepMountsOf, which the volume check reads the directories of) is not the
// one the sandbox will take from the inputs that are in use now (DepMountsFor): a record found by key and generation says what
// was prepared, and nothing else ties its ecosystem and tool to the inputs. The refusal is a *StaleVolume.
func MountsAgree(rec evidence.DependencyPreparation, in KeyInput) error {
	if !slices.Equal(DepMountsOf(rec), DepMountsFor(in, rec.Volume)) {
		return &StaleVolume{"its record names the mounts of " + rec.Ecosystem + " " + rec.BuildTool + " " + rec.BuildToolVersion + ", not those of " + in.Ecosystem + " " + in.Tool + " " + in.ToolVersion}
	}
	return nil
}
