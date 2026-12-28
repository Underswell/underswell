// Package open holds the Dockerfile of the open mode's base image, so that the command builds it on its own machine.
package open

import _ "embed"

// Dockerfile is the text of the base image; its one build argument, UW_CORE, names the image with the binaries.
//
//go:embed Dockerfile
var Dockerfile string
