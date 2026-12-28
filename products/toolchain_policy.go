// Package products holds the release's data files that Go code reads; the owner files themselves stay where they are.
package products

import _ "embed"

// ToolchainPolicy is products/toolchain-policy.tsv as this build carries it: the release's toolchain policy of the
// dynamic sandbox (an owner file; the build embeds it, nothing edits it here).
//
//go:embed toolchain-policy.tsv
var ToolchainPolicy []byte
