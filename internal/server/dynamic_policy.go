package server

import (
	"errors"
	"io/fs"
	"os"

	"underswell/internal/toolchain"
)

// toolchainPolicy is the release's policy file; the binary's composition root hands it over with SetToolchainPolicy.
var toolchainPolicy []byte

// SetToolchainPolicy sets the release's toolchain policy, the owner's file as the build embeds it.
func SetToolchainPolicy(p []byte) { toolchainPolicy = p }

// dynamicPolicy is the toolchain policy this process runs: the release's file with the installation's overlay laid on
// it. An overlay that does not narrow the policy stops the start; a missing file is an error, never the bare policy.
func dynamicPolicy(o Options) ([]byte, error) {
	if len(toolchainPolicy) == 0 {
		return nil, errors.New("server: this build carries no toolchain policy")
	}
	if o.ToolchainPins == "" {
		return toolchain.MergeOverlay(toolchainPolicy, nil)
	}
	overlay, err := os.ReadFile(o.ToolchainPins)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("server: --toolchain-pins names a file that is not there")
	}
	if err != nil {
		return nil, err
	}
	return toolchain.MergeOverlay(toolchainPolicy, overlay)
}
