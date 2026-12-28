package tdd

import (
	"slices"
	"strings"
)

// The Swift path table: the control files of a Swift package, the names the job reserves at the workspace root, the
// file ID of a test file, and the paths that a case-insensitive volume holds as one. A flat, dependency-free package
// has its manifest and its Sources and Tests directories at the workspace root.
var swiftControl = []string{".build/", ".swift-version", ".swiftpm/", "Package.resolved", "Package.swift", "Plugins/"}

// swiftReservedRoots are the root names the job writes or the toolchain owns; ".uw-" followed by anything is reserved too.
var swiftReservedRoots = []string{".build", ".swiftpm", "Package.resolved", "events.jsonl", "xunit.xml"}

// swiftFileID gives the file ID of a test file, "Target/File.swift" for "Tests/Target/.../File.swift": #fileID is the module, which is the
// test target, and the file's base name. A path that is not under Tests/<Target>/, not a .swift file or not clean has none.
func swiftFileID(p string) (string, bool) {
	parts := strings.Split(p, "/")
	if len(parts) < 3 || parts[0] != "Tests" || !strings.HasSuffix(p, ".swift") || parts[len(parts)-1] == ".swift" {
		return "", false
	}
	for _, c := range parts {
		if c == "" || c == "." || c == ".." {
			return "", false
		}
	}
	return parts[1] + "/" + parts[len(parts)-1], true
}

// swiftTestFile accepts a Swift test source file.
func swiftTestFile(p string) bool {
	_, ok := swiftFileID(p)
	return ok
}

// swiftReserved names the reserved root name that p starts with, "" for none.
func swiftReserved(p string) string {
	root, _, _ := strings.Cut(p, "/")
	if strings.HasPrefix(root, ".uw-") || slices.Contains(swiftReservedRoots, root) {
		return root
	}
	return ""
}

// swiftFold returns two different paths among names, or two of their directories, that the case-insensitive volumes hold as one;
// "", "" when there is none. Unicode normalization forms are not folded (a recorded limit).
func swiftFold(names []string) (string, string) {
	seen := map[string]string{}
	for _, n := range names {
		parts := strings.Split(n, "/")
		for i := range parts {
			prefix := strings.Join(parts[:i+1], "/")
			key := strings.ToLower(prefix)
			if prev, ok := seen[key]; ok && prev != prefix {
				return prev, prefix
			}
			seen[key] = prefix
		}
	}
	return "", ""
}
