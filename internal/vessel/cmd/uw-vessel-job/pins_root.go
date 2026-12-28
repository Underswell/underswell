package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// The only places a root may be: a .xctoolchain directly under the Toolchains directory and a
// .sdk directly under the SDKs directory of the Command Line Tools (the places the profile reads).
var (
	pinToolchains = filepath.Dir(cltRoot) + "/Toolchains"
	pinSDKs       = cltRoot + "/SDKs"
)

// pinRoot finds a root as a real path: the toolchain is the directory above usr/bin of the swift
// found on PATH, the SDK is SDKROOT. A root that is not exactly one directory of the kind named
// above, or that is a link or has a link on its way, is an error.
func pinRoot(h pinHost, which string) (string, error) {
	root, parent, suffix := h.getenv("SDKROOT"), pinSDKs, ".sdk"
	if which == "toolchain" {
		swift, err := h.lookPath("swift")
		if err != nil {
			return "", err
		}
		bin := filepath.Dir(swift)
		if !filepath.IsAbs(swift) || filepath.Base(swift) != "swift" || filepath.Base(bin) != "bin" || filepath.Base(filepath.Dir(bin)) != "usr" {
			return "", errors.New("swift on PATH is not at TOOLCHAIN/usr/bin/swift: " + swift)
		}
		if filepath.Clean(swift) != swift {
			return "", errors.New("swift on PATH is not a canonical path (it would be measured as another one): " + swift)
		}
		root, parent, suffix = filepath.Dir(filepath.Dir(bin)), pinToolchains, ".xctoolchain"
	}
	if !filepath.IsAbs(root) {
		return "", errors.New(which + " root is not an absolute path")
	}
	// The value is judged as it was given: a path that cleans to another one is refused, never
	// cleaned, because the later steps and the measurement use this very text. The one allowed
	// difference is a single trailing slash on SDKROOT, which names the same directory.
	raw := root
	if which == "sdk" && len(root) > 1 {
		root = strings.TrimSuffix(root, "/")
	}
	if filepath.Clean(root) != root {
		return "", fmt.Errorf("%s root %q is not a canonical path (it cleans to %s)", which, raw, filepath.Clean(root))
	}
	if filepath.Dir(root) != parent || !strings.HasSuffix(root, suffix) || root == parent+"/"+suffix {
		return "", fmt.Errorf("%s root %s is not a %s directory directly under %s", which, root, suffix, parent)
	}
	resolved, err := h.resolve(root)
	if err != nil {
		return "", err
	}
	if resolved != root {
		return "", fmt.Errorf("%s root %s is or goes through a link (%s)", which, root, resolved)
	}
	return root, nil
}
