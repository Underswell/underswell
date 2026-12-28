package tdd

import (
	"slices"
	"strconv"
	"strings"
)

// pythonRootRefusal says why name cannot be a top folder of implementation in the root alone, or "".
func pythonRootRefusal(name string) string {
	switch {
	case strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_"):
		return "is a hidden or private folder"
	case strings.HasSuffix(name, ".egg"):
		return "is package metadata, which can register a pytest plugin"
	case strings.HasPrefix(name, "pytest_"):
		return "would hide a pytest plugin"
	}
	return pythonFamilyRefusal(pythonRefusedInRoot, name)
}

// pythonFolderRefusal says why name cannot be a top folder of implementation in either layout, or "".
func pythonFolderRefusal(name string) string {
	if strings.HasSuffix(name, ".egg-info") || strings.HasSuffix(name, ".dist-info") {
		return "is package metadata, which can register a pytest plugin"
	}
	if why := pythonFamilyRefusal(pythonRefused, name); why != "" {
		return why
	}
	if slices.Contains(pythonStdlib, name) || slices.Contains(pythonStdlibPrivate, name) {
		return "would hide a standard library module"
	}
	return ""
}

// pythonImplementationProblem says why an implementation entry is not accepted (rule 7 (e)), or "".
func pythonImplementationProblem(entry string) string {
	const accepted = "; accepted: a file or folder inside a package folder, at the root (name/) or under src/ (src/name/)"
	rest, under := strings.CutPrefix(entry, "src/")
	top, _, inside := strings.Cut(rest, "/")
	if !inside || top == "" || !under && top == "src" {
		return "is not inside a package folder (a single module in the root or directly in src/ is not accepted)" + accepted
	}
	why := ""
	if !under {
		why = pythonRootRefusal(top)
	}
	if why == "" {
		why = pythonFolderRefusal(top)
	}
	if why != "" {
		return "has the folder " + strconv.Quote(top) + ", which " + why + accepted
	}
	return ""
}
